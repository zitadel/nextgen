package support

import (
	"path/filepath"
	"runtime"

	"github.com/joho/godotenv"
)

func init() {
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		return
	}
	root := filepath.Join(filepath.Dir(filename), "..", "..", "..")
	_ = godotenv.Load(filepath.Join(root, ".env"))
}
