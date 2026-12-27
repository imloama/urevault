package crypto

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"golang.org/x/crypto/argon2"
)

const (
	VaultMagic        = "REVAULT1"
	VaultVersion      = 1
	DefaultTime       = 3
	DefaultMemoryKiB  = 64 * 1024
	DefaultThreads    = 4
	SaltSize          = 16
	NonceSize         = 12
	KeySize           = 32
	ChunkPlainMaxSize = 4 * 1024 * 1024
	MaxHeaderSize     = 16 * 1024 * 1024
	verifyMessage     = "REVAULT-VAULT-VERIFY-V1"
)

var (
	ErrInvalidMagic      = errors.New("invalid vault file format")
	ErrUnsupportedVer    = errors.New("unsupported vault version")
	ErrWrongPassword     = errors.New("wrong master password")
	ErrVaultCorrupted    = errors.New("vault data corrupted or tampered")
	ErrVaultTruncated    = errors.New("vault stream truncated unexpectedly")
	ErrEmptyPassword     = errors.New("master password cannot be empty")
	ErrHeaderTooLarge    = errors.New("vault header exceeds maximum allowed size")
)

type KDFParams struct {
	Algorithm string `json:"algorithm"`
	Time      uint32 `json:"time"`
	MemoryKiB uint32 `json:"memoryKiB"`
	Threads   uint8  `json:"threads"`
	SaltB64   string `json:"saltB64"`
}

type VaultEntryMeta struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	LogicalPath string `json:"logicalPath"`
	Kind        string `json:"kind"`
	TarPrefix   string `json:"tarPrefix"`
	SizeBytes   int64  `json:"sizeBytes"`
	FileCount   int    `json:"fileCount"`
}

type VaultHeader struct {
	Version        int              `json:"version"`
	KDF            KDFParams        `json:"kdf"`
	BaseNonceB64   string           `json:"baseNonceB64"`
	VerifierHMAC   string           `json:"verifierHmacB64"`
	ChunkSize      int              `json:"chunkSize"`
	CreatedAt      string           `json:"createdAt"`
	Entries        []VaultEntryMeta `json:"entries"`
}

func deriveKeys(password string, params KDFParams) (encKey []byte, verifyKey []byte, err error) {
	if password == "" {
		return nil, nil, ErrEmptyPassword
	}
	salt, err := base64.StdEncoding.DecodeString(params.SaltB64)
	if err != nil || len(salt) != SaltSize {
		return nil, nil, ErrVaultCorrupted
	}
	if params.Time == 0 || params.MemoryKiB == 0 || params.Threads == 0 {
		return nil, nil, ErrVaultCorrupted
	}
	material := argon2.IDKey([]byte(password), salt, params.Time, params.MemoryKiB, params.Threads, KeySize*2)
	return material[:KeySize], material[KeySize:], nil
}

func computeVerifier(verifyKey []byte) string {
	mac := hmac.New(sha256.New, verifyKey)
	mac.Write([]byte(verifyMessage))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func verifyPasswordAgainstHeader(password string, hdr *VaultHeader) ([]byte, error) {
	encKey, verifyKey, err := deriveKeys(password, hdr.KDF)
	if err != nil {
		return nil, err
	}
	expected := computeVerifier(verifyKey)
	actualBytes, err := base64.StdEncoding.DecodeString(hdr.VerifierHMAC)
	if err != nil {
		return nil, ErrVaultCorrupted
	}
	expectedBytes, _ := base64.StdEncoding.DecodeString(expected)
	if !hmac.Equal(actualBytes, expectedBytes) {
		return nil, ErrWrongPassword
	}
	return encKey, nil
}

func makeChunkNonce(baseNonce []byte, chunkIndex uint64) []byte {
	nonce := make([]byte, NonceSize)
	copy(nonce, baseNonce)
	var idxBuf [8]byte
	binary.BigEndian.PutUint64(idxBuf[:], chunkIndex)
	for i := 0; i < 8; i++ {
		nonce[4+i] ^= idxBuf[i]
	}
	return nonce
}

func makeChunkAAD(chunkIndex uint64, isFinal byte) []byte {
	aad := make([]byte, 9)
	binary.BigEndian.PutUint64(aad[:8], chunkIndex)
	aad[8] = isFinal
	return aad
}

type chunkEncryptWriter struct {
	w         io.Writer
	aead      cipher.AEAD
	baseNonce []byte
	chunkSize int
	buf       []byte
	index     uint64
	closed    bool
}

func newChunkEncryptWriter(w io.Writer, aead cipher.AEAD, baseNonce []byte, chunkSize int) *chunkEncryptWriter {
	return &chunkEncryptWriter{
		w:         w,
		aead:      aead,
		baseNonce: baseNonce,
		chunkSize: chunkSize,
		buf:       make([]byte, 0, chunkSize),
	}
}

func (cw *chunkEncryptWriter) flushChunk(isFinal byte) error {
	nonce := makeChunkNonce(cw.baseNonce, cw.index)
	aad := makeChunkAAD(cw.index, isFinal)
	sealed := cw.aead.Seal(nil, nonce, cw.buf, aad)

	var frameHdr [5]byte
	binary.BigEndian.PutUint32(frameHdr[:4], uint32(len(sealed)))
	frameHdr[4] = isFinal

	if _, err := cw.w.Write(frameHdr[:]); err != nil {
		return err
	}
	if _, err := cw.w.Write(sealed); err != nil {
		return err
	}
	cw.index++
	cw.buf = cw.buf[:0]
	return nil
}

func (cw *chunkEncryptWriter) Write(p []byte) (int, error) {
	if cw.closed {
		return 0, errors.New("writer already closed")
	}
	total := 0
	for len(p) > 0 {
		avail := cw.chunkSize - len(cw.buf)
		if avail == 0 {
			if err := cw.flushChunk(0x00); err != nil {
				return total, err
			}
			avail = cw.chunkSize
		}
		n := len(p)
		if n > avail {
			n = avail
		}
		cw.buf = append(cw.buf, p[:n]...)
		p = p[n:]
		total += n
	}
	return total, nil
}

func (cw *chunkEncryptWriter) Close() error {
	if cw.closed {
		return nil
	}
	cw.closed = true
	return cw.flushChunk(0x01)
}

type chunkDecryptReader struct {
	r         io.Reader
	aead      cipher.AEAD
	baseNonce []byte
	index     uint64
	plain     []byte
	offset    int
	done      bool
}

func newChunkDecryptReader(r io.Reader, aead cipher.AEAD, baseNonce []byte) *chunkDecryptReader {
	return &chunkDecryptReader{
		r:         r,
		aead:      aead,
		baseNonce: baseNonce,
	}
}

func (cr *chunkDecryptReader) readNextFrame() error {
	var frameHdr [5]byte
	if _, err := io.ReadFull(cr.r, frameHdr[:]); err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return ErrVaultTruncated
		}
		return err
	}
	ctLen := binary.BigEndian.Uint32(frameHdr[:4])
	isFinal := frameHdr[4]
	if isFinal != 0x00 && isFinal != 0x01 {
		return ErrVaultCorrupted
	}
	if ctLen < uint32(cr.aead.Overhead()) || ctLen > uint32(ChunkPlainMaxSize+cr.aead.Overhead()+1024) {
		return ErrVaultCorrupted
	}

	ct := make([]byte, ctLen)
	if _, err := io.ReadFull(cr.r, ct); err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return ErrVaultTruncated
		}
		return err
	}

	nonce := makeChunkNonce(cr.baseNonce, cr.index)
	aad := makeChunkAAD(cr.index, isFinal)
	pt, err := cr.aead.Open(nil, nonce, ct, aad)
	if err != nil {
		return ErrVaultCorrupted
	}
	cr.index++
	cr.plain = pt
	cr.offset = 0

	if isFinal == 0x01 {
		var trailing [1]byte
		n, err := cr.r.Read(trailing[:])
		if n > 0 || (err != nil && !errors.Is(err, io.EOF)) {
			return ErrVaultCorrupted
		}
		cr.done = true
	}
	return nil
}

func (cr *chunkDecryptReader) Read(p []byte) (int, error) {
	for cr.offset >= len(cr.plain) {
		if cr.done {
			return 0, io.EOF
		}
		if err := cr.readNextFrame(); err != nil {
			return 0, err
		}
	}
	n := copy(p, cr.plain[cr.offset:])
	cr.offset += n
	return n, nil
}

func readVaultHeader(r io.Reader) (*VaultHeader, error) {
	var magic [8]byte
	if _, err := io.ReadFull(r, magic[:]); err != nil {
		return nil, ErrInvalidMagic
	}
	if string(magic[:]) != VaultMagic {
		return nil, ErrInvalidMagic
	}
	var hdrLen uint32
	if err := binary.Read(r, binary.BigEndian, &hdrLen); err != nil {
		return nil, ErrVaultCorrupted
	}
	if hdrLen == 0 || hdrLen > MaxHeaderSize {
		return nil, ErrHeaderTooLarge
	}
	hdrBytes := make([]byte, hdrLen)
	if _, err := io.ReadFull(r, hdrBytes); err != nil {
		return nil, ErrVaultTruncated
	}
	var hdr VaultHeader
	if err := json.Unmarshal(hdrBytes, &hdr); err != nil {
		return nil, ErrVaultCorrupted
	}
	if hdr.Version != VaultVersion {
		return nil, ErrUnsupportedVer
	}
	return &hdr, nil
}

func writeVaultHeader(w io.Writer, hdr *VaultHeader) error {
	hdrBytes, err := json.Marshal(hdr)
	if err != nil {
		return err
	}
	if _, err := w.Write([]byte(VaultMagic)); err != nil {
		return err
	}
	if err := binary.Write(w, binary.BigEndian, uint32(len(hdrBytes))); err != nil {
		return err
	}
	_, err = w.Write(hdrBytes)
	return err
}

func newVaultHeaderAndAEAD(password string, entries []VaultEntryMeta) (*VaultHeader, cipher.AEAD, []byte, error) {
	if password == "" {
		return nil, nil, nil, ErrEmptyPassword
	}
	salt := make([]byte, SaltSize)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return nil, nil, nil, err
	}
	baseNonce := make([]byte, NonceSize)
	if _, err := io.ReadFull(rand.Reader, baseNonce); err != nil {
		return nil, nil, nil, err
	}
	kdf := KDFParams{
		Algorithm: "argon2id",
		Time:      DefaultTime,
		MemoryKiB: DefaultMemoryKiB,
		Threads:   DefaultThreads,
		SaltB64:   base64.StdEncoding.EncodeToString(salt),
	}
	encKey, verifyKey, err := deriveKeys(password, kdf)
	if err != nil {
		return nil, nil, nil, err
	}
	block, err := aes.NewCipher(encKey)
	if err != nil {
		return nil, nil, nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, nil, nil, err
	}
	hdr := &VaultHeader{
		Version:      VaultVersion,
		KDF:          kdf,
		BaseNonceB64: base64.StdEncoding.EncodeToString(baseNonce),
		VerifierHMAC: computeVerifier(verifyKey),
		ChunkSize:    ChunkPlainMaxSize,
		CreatedAt:    time.Now().Format(time.RFC3339),
		Entries:      entries,
	}
	return hdr, aead, baseNonce, nil
}

func openVaultAEAD(password string, hdr *VaultHeader) (cipher.AEAD, []byte, error) {
	encKey, err := verifyPasswordAgainstHeader(password, hdr)
	if err != nil {
		return nil, nil, err
	}
	baseNonce, err := base64.StdEncoding.DecodeString(hdr.BaseNonceB64)
	if err != nil || len(baseNonce) != NonceSize {
		return nil, nil, ErrVaultCorrupted
	}
	block, err := aes.NewCipher(encKey)
	if err != nil {
		return nil, nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, nil, err
	}
	return aead, baseNonce, nil
}

func VerifyVaultHeader(vaultPath, password string) (*VaultHeader, error) {
	f, err := os.Open(vaultPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	hdr, err := readVaultHeader(f)
	if err != nil {
		return nil, err
	}
	if _, err := verifyPasswordAgainstHeader(password, hdr); err != nil {
		return nil, err
	}
	return hdr, nil
}

func ReadVaultHeaderOnly(vaultPath string) (*VaultHeader, error) {
	f, err := os.Open(vaultPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readVaultHeader(f)
}

func EncryptTarGzVault(vaultPath, password string, entries []VaultEntryMeta, writeTar func(tw *tar.Writer) error) error {
	hdr, aead, baseNonce, err := newVaultHeaderAndAEAD(password, entries)
	if err != nil {
		return err
	}
	tmpPath := vaultPath + ".tmp"
	f, err := os.Create(tmpPath)
	if err != nil {
		return err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = f.Close()
			_ = os.Remove(tmpPath)
		}
	}()

	bw := bufio.NewWriterSize(f, 1024*1024)
	if err := writeVaultHeader(bw, hdr); err != nil {
		return err
	}
	cw := newChunkEncryptWriter(bw, aead, baseNonce, ChunkPlainMaxSize)
	gzw, err := gzip.NewWriterLevel(cw, gzip.DefaultCompression)
	if err != nil {
		return err
	}
	tw := tar.NewWriter(gzw)

	if err := writeTar(tw); err != nil {
		return err
	}
	if err := tw.Close(); err != nil {
		return err
	}
	if err := gzw.Close(); err != nil {
		return err
	}
	if err := cw.Close(); err != nil {
		return err
	}
	if err := bw.Flush(); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	cleanup = false
	return os.Rename(tmpPath, vaultPath)
}

func DecryptTarGzVault(vaultPath, password string, onEntry func(hdr *tar.Header, r io.Reader) error) (*VaultHeader, error) {
	f, err := os.Open(vaultPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	br := bufio.NewReaderSize(f, 1024*1024)
	hdr, err := readVaultHeader(br)
	if err != nil {
		return nil, err
	}
	aead, baseNonce, err := openVaultAEAD(password, hdr)
	if err != nil {
		return nil, err
	}
	cr := newChunkDecryptReader(br, aead, baseNonce)
	gzr, err := gzip.NewReader(cr)
	if err != nil {
		return nil, ErrVaultCorrupted
	}
	defer gzr.Close()

	tr := tar.NewReader(gzr)
	for {
		th, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			if errors.Is(err, ErrVaultTruncated) || errors.Is(err, ErrVaultCorrupted) {
				return nil, err
			}
			return nil, fmt.Errorf("%w: %v", ErrVaultCorrupted, err)
		}
		if err := onEntry(th, tr); err != nil {
			return nil, err
		}
	}
	// Drain gzip trailer and verify final authenticated frame was consumed.
	if _, err := io.Copy(io.Discard, gzr); err != nil {
		if errors.Is(err, ErrVaultTruncated) || errors.Is(err, ErrVaultCorrupted) {
			return nil, err
		}
		return nil, ErrVaultCorrupted
	}
	if !cr.done {
		if err := cr.readNextFrame(); err != nil && !errors.Is(err, io.EOF) {
			return nil, err
		}
		if !cr.done {
			return nil, ErrVaultTruncated
		}
	}
	return hdr, nil
}

func ShredFile(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return errors.New("cannot shred a directory")
	}
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	size := info.Size()
	zeroBuf := make([]byte, 1024*1024)
	var written int64
	for written < size {
		n := size - written
		if n > int64(len(zeroBuf)) {
			n = int64(len(zeroBuf))
		}
		if _, err := f.Write(zeroBuf[:n]); err != nil {
			_ = f.Close()
			return err
		}
		written += n
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Remove(path)
}
