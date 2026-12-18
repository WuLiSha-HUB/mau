package fs

import (
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// GrepProgress 是一次 text-grep 扫描的进度快照——超时回执用它标注「扫到哪里了」。
type GrepProgress struct {
	// Dir 扫描根（用户传入的 dir 参数）
	Dir string
	// Keyword 搜索关键词
	Keyword string
	// Total 待扫文件总数（collectFiles 结果）
	Total int
	// Scanned 已处理文件数（含读失败 / 解码跳过的）
	Scanned int
	// Hits 已命中条数（全量计数，不受 limit 截断影响）
	Hits int
	// Current 当前文件相对路径
	Current string
	// Aborted 已收到中止信号（宿主超时）
	Aborted bool
	// Finished 扫描已退出（正常完成或中止返回）
	Finished bool
}

// Summary 进度摘要文字——超时回执的「扫到哪了」。
func (p GrepProgress) Summary() string {
	text := "已扫描 " + strconv.Itoa(p.Scanned) + "/" + strconv.Itoa(p.Total) + " 个文件"
	if p.Current != "" {
		text += "（当前 " + p.Current + "）"
	}
	text += "，已命中 " + strconv.Itoa(p.Hits) + " 条"
	if p.Aborted {
		text += "——已按超时中止"
	}
	return text
}

// GrepJob 是一次扫描的进度与取消句柄。
//
// 登记键 = 整包参数 JSON（宿主 dog.ArgsJSON 同串）——宿主超时面按同键读进度 / 下中止信号。
type GrepJob struct {
	mu        sync.Mutex
	key       string
	progress  GrepProgress
	updatedAt time.Time
}

// grepJobs 扫描登记表——键 = 参数整包 JSON → *GrepJob。
var grepJobs sync.Map

// grepJobSeq 是 BeginGrepJob 计数——定期清扫已结束的旧条目（防登记表随调用累积）。
var grepJobSeq atomic.Int64

// BeginGrepJob 登记一次扫描并返回句柄（同键旧条目被替换）。
func BeginGrepJob(key, dir, keyword string) *GrepJob {
	job := &GrepJob{
		key:       key,
		progress:  GrepProgress{Dir: dir, Keyword: keyword},
		updatedAt: time.Now(),
	}
	grepJobs.Store(key, job)
	if grepJobSeq.Add(1)%64 == 0 {
		pruneGrepJobs()
	}
	return job
}

// pruneGrepJobs 清扫已结束且过旧的登记（10 分钟窗口——超时回执的读取留足余量）。
func pruneGrepJobs() {
	cutoff := time.Now().Add(-10 * time.Minute)
	grepJobs.Range(func(key, value any) bool {
		job, ok := value.(*GrepJob)
		if !ok {
			return true
		}
		job.mu.Lock()
		stale := job.progress.Finished && job.updatedAt.Before(cutoff)
		job.mu.Unlock()
		if stale {
			grepJobs.Delete(key)
		}
		return true
	})
}

// AbortGrep 给指定扫描下发中止信号（宿主超时用）——无该键（已结束 / 非 grep 调用）返回 false。
func AbortGrep(key string) bool {
	value, ok := grepJobs.Load(key)
	if !ok {
		return false
	}
	job, ok := value.(*GrepJob)
	if !ok {
		return false
	}
	job.mu.Lock()
	job.progress.Aborted = true
	job.updatedAt = time.Now()
	job.mu.Unlock()
	return true
}

// GrepProgressOf 读指定扫描的进度快照。
func GrepProgressOf(key string) (GrepProgress, bool) {
	value, ok := grepJobs.Load(key)
	if !ok {
		return GrepProgress{}, false
	}
	job, ok := value.(*GrepJob)
	if !ok {
		return GrepProgress{}, false
	}
	job.mu.Lock()
	defer job.mu.Unlock()
	return job.progress, true
}

// Aborted 是否已收到中止信号。
func (j *GrepJob) Aborted() bool {
	if j == nil {
		return false
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.progress.Aborted
}

// Progress 进度快照。
func (j *GrepJob) Progress() GrepProgress {
	if j == nil {
		return GrepProgress{}
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.progress
}

// setTotal 记录待扫文件总数。
func (j *GrepJob) setTotal(total int) {
	j.mu.Lock()
	j.progress.Total = total
	j.updatedAt = time.Now()
	j.mu.Unlock()
}

// setProgress 记录扫描推进——当前文件 / 已处理数 / 已命中。
func (j *GrepJob) setProgress(current string, scanned, hits int) {
	j.mu.Lock()
	j.progress.Current = current
	j.progress.Scanned = scanned
	j.progress.Hits = hits
	j.updatedAt = time.Now()
	j.mu.Unlock()
}

// finish 标记扫描退出（进度保留可读——宿主超时消息可能在退出后才取）。
func (j *GrepJob) finish(scanned, hits int) {
	j.mu.Lock()
	j.progress.Scanned = scanned
	j.progress.Hits = hits
	j.progress.Finished = true
	j.updatedAt = time.Now()
	j.mu.Unlock()
}
