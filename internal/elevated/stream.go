package elevated

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"sync"
	"time"

	"bothside/internal/ops"
)

// 管理员进程和 bothside 主程序是两个进程。管理员进程把执行过程一行一行写进
// "任务文件.log"，主程序一边等一边读，转交给页面，这样管理员部分也能实时显示。

func logFile(taskFile string) string { return taskFile + ".log" }

// record 是过程文件里的一行：要么是新的一步，要么是一行内容。
type record struct {
	Step string   `json:"step,omitempty"`
	Kind ops.Kind `json:"kind,omitempty"`
	Text string   `json:"text,omitempty"`
}

// fileLogger 把过程写进文件，在管理员进程里使用。
type fileLogger struct {
	mu sync.Mutex
	f  *os.File
}

func (l *fileLogger) write(r record) {
	data, _ := json.Marshal(r)
	l.mu.Lock()
	defer l.mu.Unlock()
	_, _ = l.f.Write(append(data, '\n'))
}

func (l *fileLogger) Step(title string)              { l.write(record{Step: title}) }
func (l *fileLogger) Log(kind ops.Kind, text string) { l.write(record{Kind: kind, Text: text}) }

// follow 把管理员进程写进 file 的过程转交给 log，直到 stop 关闭；结束前再读一次，不漏掉最后几行。
func follow(file string, log ops.Logger, stop <-chan struct{}) {
	var offset int64
	var pending []byte
	read := func() {
		f, err := os.Open(file)
		if err != nil {
			return
		}
		defer f.Close()
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			return
		}
		data, _ := io.ReadAll(f)
		offset += int64(len(data))
		pending = append(pending, data...)
		for {
			i := bytes.IndexByte(pending, '\n')
			if i < 0 {
				break
			}
			var r record
			if json.Unmarshal(pending[:i], &r) == nil {
				if r.Step != "" {
					log.Step(r.Step)
				} else {
					log.Log(r.Kind, r.Text)
				}
			}
			pending = pending[i+1:]
		}
	}
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			read()
			return
		case <-ticker.C:
			read()
		}
	}
}
