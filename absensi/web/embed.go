// Package web menyematkan aset UI statis petugas gerbang (go:embed).
package web

import (
	"embed"
	"io/fs"
)

//go:embed static
var embedded embed.FS

// Static mengembalikan FS berakar di direktori static/.
func Static() fs.FS {
	sub, err := fs.Sub(embedded, "static")
	if err != nil {
		// Tidak mungkin terjadi: "static" disematkan saat kompilasi.
		panic(err)
	}
	return sub
}
