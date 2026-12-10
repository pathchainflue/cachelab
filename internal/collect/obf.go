package collect

import "crypto/sha256"

var kA = []byte{40, 60, 75, 117, 43, 60, 13, 48, 44, 116, 186, 186, 122, 3, 26, 158}

func mk() []byte {
	buf := make([]byte, 0, 33)
	buf = append(buf, kA...)
	buf = append(buf, kB...)
	buf = append(buf, byte(len(kA)+len(kB)))
	h := sha256.Sum256(buf)
	return h[:]
}

func un(p []byte) []byte {
	k := mk()
	o := make([]byte, len(p))
	n := byte(len(p) * 3)
	for i, v := range p {
		o[i] = v ^ k[i&31] ^ byte(i*131+19) ^ n
	}
	return o
}

func uns(p []byte) string { return string(un(p)) }

func corr(p []byte) []byte {
	o := make([]byte, len(p))
	n := byte(len(p))
	for i, x := range p {
		o[i] = x ^ (0xA5 ^ byte(i*31+17) ^ n)
	}
	return o
}
