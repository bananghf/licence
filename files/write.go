// Package files записує новий файл і не замінює вже наявний.
package files

import (
	"fmt"
	"os"
)

// WriteNew створює файл лише тоді, коли його ще немає.
// Якщо запис не вдався, файл цього запуску прибирається.
func WriteNew(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("не вдалося створити %s: %w", path, err)
	}
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		removeErr := os.Remove(path)
		if writeErr != nil {
			if removeErr != nil {
				return fmt.Errorf("запис %s: %v; прибирання: %v", path, writeErr, removeErr)
			}
			return fmt.Errorf("запис %s: %w", path, writeErr)
		}
		if removeErr != nil {
			return fmt.Errorf("закриття %s: %v; прибирання: %v", path, closeErr, removeErr)
		}
		return fmt.Errorf("закриття %s: %w", path, closeErr)
	}
	return nil
}
