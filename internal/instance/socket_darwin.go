package instance

import "os"

func observeSocket(address string) (staleClaim, error) {
	info, err := os.Lstat(address)
	return staleClaim{info: info}, err
}
