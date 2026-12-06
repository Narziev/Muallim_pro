package main

import (
	"os"
	"runtime"
)

func main() {
	// Software rendering avoids OpenGL driver crashes on older machines.
	if os.Getenv("FYNE_RENDER") == "" {
		os.Setenv("FYNE_RENDER", "software")
	}
	if runtime.GOOS == "windows" {
		if os.Getenv("GALLIUM_DRIVER") == "" {
			os.Setenv("GALLIUM_DRIVER", "llvmpipe")
		}
		if os.Getenv("LIBGL_ALWAYS_SOFTWARE") == "" {
			os.Setenv("LIBGL_ALWAYS_SOFTWARE", "1")
		}
	}
	NewAppController().Run()
}
