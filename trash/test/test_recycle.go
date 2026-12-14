package main

import (
	"fmt"
	"io/ioutil"
	"os/user"
	"path/filepath"
)

func main() {
	u, err := user.Current()
	if err != nil {
		panic(err)
	}
	sid := u.Uid
	recycleBinPath := filepath.Join("C:\\$Recycle.Bin", sid)
	files, err := ioutil.ReadDir(recycleBinPath)
	if err != nil {
		fmt.Println("Error reading recycle bin:", err)
		return
	}
	for _, f := range files {
		if f.Name()[:2] == "$I" {
			data, _ := ioutil.ReadFile(filepath.Join(recycleBinPath, f.Name()))
			fmt.Printf("File: %s, Size: %d\n", f.Name(), len(data))
			fmt.Printf("Data: %x\n", data[:min(len(data), 64)])
			break
		}
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
