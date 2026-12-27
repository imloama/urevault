package scanner

import (
	"strings"
	"syscall"
	"unsafe"

	"github.com/imloama/urevault/internal/models"
	"golang.org/x/sys/windows"
)

func ScanDisks() []models.DiskVolume {
	var bufLen uint32 = 256
	buf := make([]uint16, bufLen)
	n, err := windows.GetLogicalDriveStrings(bufLen, &buf[0])
	if err != nil || n == 0 {
		return nil
	}
	if n > bufLen {
		buf = make([]uint16, n+1)
		n, err = windows.GetLogicalDriveStrings(n, &buf[0])
		if err != nil {
			return nil
		}
	}

	raw := windows.UTF16ToString(buf[:n])
	_ = raw
	var drives []string
	start := 0
	for i := uint32(0); i < n; i++ {
		if buf[i] == 0 {
			if int(i) > start {
				drives = append(drives, syscall.UTF16ToString(buf[start:i]))
			}
			start = int(i) + 1
		}
	}

	sysDrive := strings.ToUpper(strings.TrimSuffix(getEnvDefault("SystemDrive", "C:"), `\`) + `\`)
	var out []models.DiskVolume
	for _, root := range drives {
		rootPtr, err := windows.UTF16PtrFromString(root)
		if err != nil {
			continue
		}
		dtype := windows.GetDriveType(rootPtr)
		if dtype != windows.DRIVE_FIXED && dtype != windows.DRIVE_REMOVABLE {
			continue
		}
		var freeBytesAvail, totalBytes, totalFreeBytes uint64
		if err := windows.GetDiskFreeSpaceEx(rootPtr, &freeBytesAvail, &totalBytes, &totalFreeBytes); err != nil {
			continue
		}
		var volNameBuf [256]uint16
		var fsNameBuf [64]uint16
		var serial, maxComp, flags uint32
		_ = windows.GetVolumeInformation(
			rootPtr,
			&volNameBuf[0], uint32(len(volNameBuf)),
			&serial, &maxComp, &flags,
			&fsNameBuf[0], uint32(len(fsNameBuf)),
		)
		_ = unsafe.Sizeof(serial)
		letter := strings.TrimSuffix(strings.ToUpper(root), `\`)
		out = append(out, models.DiskVolume{
			DriveLetter:   letter,
			Label:         windows.UTF16ToString(volNameBuf[:]),
			FileSystem:    windows.UTF16ToString(fsNameBuf[:]),
			TotalBytes:    totalBytes,
			FreeBytes:     freeBytesAvail,
			IsSystemDrive: strings.EqualFold(root, sysDrive),
		})
	}
	return out
}

func getEnvDefault(key, def string) string {
	val, ok := lookupEnv(key)
	if !ok || val == "" {
		return def
	}
	return val
}
