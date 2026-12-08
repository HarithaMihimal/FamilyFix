package storage

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"

	"familyflix/internal/db"
)

func SaveTempUpload(file multipart.File, header *multipart.FileHeader, targetDir string) (string, error) {
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return "", err
	}
	ext := strings.ToLower(filepath.Ext(header.Filename))
	out, err := os.CreateTemp(targetDir, "upload-*"+ext)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(out, file); err != nil {
		closeErr := out.Close()
		removeErr := os.Remove(out.Name())
		return "", errors.Join(err, closeErr, removeErr)
	}
	if err := out.Close(); err != nil {
		removeErr := os.Remove(out.Name())
		return "", errors.Join(err, removeErr)
	}
	return out.Name(), nil
}

func ValidateMovieFile(filePath string) error {
	if !db.SupportedFile(filePath) {
		return fmt.Errorf("unsupported file type: %s", filepath.Ext(filePath))
	}
	info, err := os.Stat(filePath)
	if err != nil {
		return err
	}
	if info.Size() == 0 {
		return fmt.Errorf("file is empty")
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("movie file must be a regular file")
	}

	file, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer file.Close()

	ext := strings.ToLower(filepath.Ext(filePath))
	var valid bool
	switch ext {
	case ".mp4", ".mov":
		valid, err = hasISOBaseMediaHeader(file, info.Size())
	case ".avi":
		valid, err = hasAVIHeader(file, info.Size())
	case ".mkv":
		valid, err = hasEBMLHeader(file, "matroska")
	case ".webm":
		valid, err = hasEBMLHeader(file, "webm")
	}
	if err != nil {
		return err
	}
	if !valid {
		return fmt.Errorf("file content does not match the %s video format", ext)
	}
	return nil
}

func hasISOBaseMediaHeader(file *os.File, fileSize int64) (bool, error) {
	const maxHeaderScan = 1 << 20
	var offset int64
	for boxes := 0; boxes < 16 && offset < maxHeaderScan; boxes++ {
		var header [16]byte
		n, err := file.ReadAt(header[:8], offset)
		if err != nil && err != io.EOF {
			return false, err
		}
		if n != 8 {
			return false, nil
		}

		boxSize := uint64(binary.BigEndian.Uint32(header[:4]))
		headerSize := uint64(8)
		if boxSize == 1 {
			n, err = file.ReadAt(header[8:], offset+8)
			if err != nil && err != io.EOF {
				return false, err
			}
			if n != 8 {
				return false, nil
			}
			boxSize = binary.BigEndian.Uint64(header[8:])
			headerSize = 16
		} else if boxSize == 0 {
			boxSize = uint64(fileSize - offset)
		}
		if boxSize < headerSize || boxSize > uint64(fileSize-offset) {
			return false, nil
		}
		if string(header[4:8]) == "ftyp" {
			return boxSize >= headerSize+8, nil
		}
		offset += int64(boxSize)
	}
	return false, nil
}

func hasAVIHeader(file *os.File, fileSize int64) (bool, error) {
	var header [24]byte
	n, err := file.ReadAt(header[:], 0)
	if err != nil && err != io.EOF {
		return false, err
	}
	if n != len(header) || string(header[:4]) != "RIFF" || string(header[8:12]) != "AVI " ||
		string(header[12:16]) != "LIST" || string(header[20:24]) != "hdrl" {
		return false, nil
	}

	riffSize := uint64(binary.LittleEndian.Uint32(header[4:8]))
	listSize := uint64(binary.LittleEndian.Uint32(header[16:20]))
	return riffSize >= 16 &&
		riffSize+8 <= uint64(fileSize) &&
		listSize >= 4 &&
		uint64(20)+listSize <= riffSize+8, nil
}

func hasEBMLHeader(file *os.File, expectedDocType string) (bool, error) {
	const maxHeaderSize = 4096
	data := make([]byte, maxHeaderSize)
	n, err := file.ReadAt(data, 0)
	if err != nil && err != io.EOF {
		return false, err
	}
	data = data[:n]
	if len(data) < 5 || string(data[:4]) != "\x1a\x45\xdf\xa3" {
		return false, nil
	}

	headerSize, sizeLength, ok := readEBMLVInt(data, 4, 8, true)
	if !ok {
		return false, nil
	}
	headerStart := 4 + sizeLength
	if headerSize > uint64(len(data)-headerStart) {
		return false, nil
	}
	headerEnd := headerStart + int(headerSize)
	foundDocType := false
	for offset := headerStart; offset < headerEnd; {
		elementID, idLength, ok := readEBMLVInt(data[:headerEnd], offset, 4, false)
		if !ok {
			return false, nil
		}
		elementSize, sizeLength, ok := readEBMLVInt(data[:headerEnd], offset+idLength, 8, true)
		if !ok {
			return false, nil
		}
		payloadStart := offset + idLength + sizeLength
		if elementSize > uint64(headerEnd-payloadStart) {
			return false, nil
		}
		payloadEnd := payloadStart + int(elementSize)
		if elementID == 0x4282 {
			if string(data[payloadStart:payloadEnd]) != expectedDocType {
				return false, nil
			}
			foundDocType = true
		}
		offset = payloadEnd
	}
	return foundDocType, nil
}

func readEBMLVInt(data []byte, offset, maxLength int, stripMarker bool) (uint64, int, bool) {
	if offset >= len(data) || data[offset] == 0 {
		return 0, 0, false
	}
	marker := byte(0x80)
	length := 1
	for data[offset]&marker == 0 {
		marker >>= 1
		length++
		if marker == 0 || length > maxLength {
			return 0, 0, false
		}
	}
	if length > maxLength || len(data)-offset < length {
		return 0, 0, false
	}

	value := uint64(data[offset])
	if stripMarker {
		value &= uint64(marker - 1)
	}
	for i := 1; i < length; i++ {
		value = value<<8 | uint64(data[offset+i])
	}
	if stripMarker && value == (uint64(1)<<(7*length))-1 {
		return 0, 0, false
	}
	return value, length, true
}
