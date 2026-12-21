package dl

import "bytes"

const (
	tsPacketSize = 188
	tsSyncByte   = 0x47
)

// CleanDisguisedTS detects and strips fake image headers (PNG, JPEG, GIF, BMP, WebP)
// or arbitrary obfuscation padding prepended before MPEG-TS packets.
// It preserves fMP4/CMAF segments and already-clean TS segments untouched.
func CleanDisguisedTS(data []byte) ([]byte, bool) {
	n := len(data)
	if n < tsPacketSize {
		return data, false
	}

	// Preserve fMP4 / CMAF boxes (ftyp, styp, moof, sidx, mdat)
	if isFMP4Box(data) {
		return data, false
	}

	// Already clean MPEG-TS starting at byte 0
	if data[0] == tsSyncByte && (n < tsPacketSize+1 || data[tsPacketSize] == tsSyncByte) {
		return data, false
	}

	// Search window: up to 128KB (handles large fake PNG/JPEG thumbnails prepended to TS)
	searchLimit := n - tsPacketSize*2
	if searchLimit > 128*1024 {
		searchLimit = 128 * 1024
	}
	if searchLimit < 0 {
		searchLimit = 0
	}

	// Primary check: 3 consecutive 188-byte aligned 0x47 sync bytes (false positive rate < 1 in 16 million)
	if n >= tsPacketSize*3 {
		limit3 := n - tsPacketSize*2 - 1
		if limit3 > 128*1024 {
			limit3 = 128 * 1024
		}
		for i := 1; i <= limit3; i++ {
			if data[i] == tsSyncByte && data[i+tsPacketSize] == tsSyncByte && data[i+tsPacketSize*2] == tsSyncByte {
				return data[i:], true
			}
		}
	}

	// Secondary check: if PNG IEND marker exists, check immediately after IEND+CRC
	if bytes.HasPrefix(data, []byte{0x89, 0x50, 0x4E, 0x47}) {
		if idx := bytes.Index(data[:minInt(n, 128*1024)], []byte("IEND")); idx > 0 && idx+8 < n {
			after := idx + 8 // IEND (4) + CRC (4)
			for i := after; i < minInt(n-tsPacketSize, after+64); i++ {
				if data[i] == tsSyncByte && data[i+tsPacketSize] == tsSyncByte {
					return data[i:], true
				}
			}
		}
	}

	// Tertiary check for very short segments (< 564 bytes): 2 aligned sync bytes
	if n >= tsPacketSize*2 && n < tsPacketSize*3 {
		for i := 1; i <= searchLimit; i++ {
			if data[i] == tsSyncByte && data[i+tsPacketSize] == tsSyncByte {
				return data[i:], true
			}
		}
	}

	return data, false
}

func isFMP4Box(data []byte) bool {
	if len(data) < 8 {
		return false
	}
	boxType := data[4:8]
	return bytes.Equal(boxType, []byte("ftyp")) ||
		bytes.Equal(boxType, []byte("styp")) ||
		bytes.Equal(boxType, []byte("moof")) ||
		bytes.Equal(boxType, []byte("sidx")) ||
		bytes.Equal(boxType, []byte("mdat")) ||
		bytes.Equal(boxType, []byte("moov"))
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
