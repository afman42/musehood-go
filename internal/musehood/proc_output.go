package musehood

import (
	"fmt"
	"os/exec"
)

// cappedOutput adalah penulis keluaran proses yang dibatasi: hanya
// separuh pertama dan separuh terakhir dari batas yang disimpan,
// sisanya dibuang (tetap dihitung). Dipakai menggantikan
// CombinedOutput pada perintah yang keluarannya dikendalikan model
// (build/test/run_code/git/ast-grep/audit) agar proses yang
// mencetak tanpa henti tidak menghabiskan memori server.
type cappedOutput struct {
	limit int
	head  []byte
	tail  []byte
	total int64
}

func (c *cappedOutput) Write(p []byte) (int, error) {
	n := len(p)
	c.total += int64(n)
	half := c.limit / 2
	if len(c.head) < half {
		take := half - len(c.head)
		if take > len(p) {
			take = len(p)
		}
		c.head = append(c.head, p[:take]...)
		p = p[take:]
	}
	if len(p) > 0 {
		c.tail = append(c.tail, p...)
		if len(c.tail) > half {
			c.tail = c.tail[len(c.tail)-half:]
		}
	}
	return n, nil
}

// Bytes mengembalikan keluaran yang disimpan; bila ada bagian yang
// dibuang, penanda jujur disisipkan di tengah.
func (c *cappedOutput) Bytes() []byte {
	if c.total <= int64(c.limit) {
		return append(append([]byte{}, c.head...), c.tail...)
	}
	marker := fmt.Sprintf("\n…(keluaran dipotong: total %d byte, hanya awal dan akhir yang disimpan)…\n", c.total)
	return append(append(append([]byte{}, c.head...), marker...), c.tail...)
}

// runCappedOutput menjalankan cmd dan menangkap stdout+stderr
// gabungan dengan batas bawaan 1 MB.
func runCappedOutput(cmd *exec.Cmd) ([]byte, error) {
	return runCappedOutputLimit(cmd, 1<<20)
}

func runCappedOutputLimit(cmd *exec.Cmd, limit int) ([]byte, error) {
	buf := &cappedOutput{limit: limit}
	cmd.Stdout = buf
	cmd.Stderr = buf
	err := cmd.Run()
	return buf.Bytes(), err
}
