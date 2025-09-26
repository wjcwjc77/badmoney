# 劣币驱逐良币问题解决方案


### 1. 原始问题
gateway选择worker时使用"最小并发"策略，但不健康的worker响应快、并发低，反而更容易被选中，导致"劣币驱逐良币"现象。


```go
func (wm *WorkerManager) GetLeastLoadedWorker() *Worker {
    var candidates []*Worker
    var minConcurrency int64 = -1
    
    // 找到所有具有最小并发的worker
    for _, worker := range wm.workers {
        concurrency := atomic.LoadInt64(&worker.concurrency)
        if minConcurrency == -1 || concurrency < minConcurrency {
            candidates = []*Worker{worker}
            minConcurrency = concurrency
        } else if concurrency == minConcurrency {
            candidates = append(candidates, worker)
        }
    }
    
    return candidates[0]
}
```

### 2. 解决方案
```go
func (wm *WorkerManager) GetBestWorker() *Worker {
    var bestCandidates []*Worker
    var bestScore float64 = math.MaxFloat64
    
    // 计算每个worker的综合分数
    for _, worker := range wm.workers {
        score := worker.currentScore(now)
        if score < bestScore {
            bestCandidates = []*Worker{worker}
            bestScore = score
        } else if score == bestScore {
            bestCandidates = append(bestCandidates, worker)
        }
    }
    
    return bestCandidates[rand.Intn(len(bestCandidates))]
}
```

#### 综合评分算法
```go
func (w *Worker) currentScore(now time.Time) float64 {
    base := float64(atomic.LoadInt64(&w.concurrency))           // 基础并发数
    ewmaMicros := float64(atomic.LoadInt64(&w.ewmaLatencyMicros))
    latencyPenalty := ewmaMicros / 100000.0                    // 延迟惩罚
    cf := float64(atomic.LoadInt64(&w.consecutiveFailures))     // 连续失败惩罚
    
    score := base + latencyPenalty + cf
    
    // 断路器惩罚
    if w.isCircuitOpen(now) {
        score += 1e6  // 熔断期间避免选择
    }
    
    return score
}
```


### 3. 验证问题存在

```bash
#启动两个worker：
python /Users/goodman/python-project/badmoney/src/worker.py --host localhost --port 38080 --error-rate 0.0 --healthy-time 60000 --unhealthy-time 1

python /Users/goodman/python-project/badmoney/src/worker.py --host localhost --port 38081 --error-rate 1.0 --healthy-time 1 --unhealthy-time 60000

# 启动网关
cd /Users/goodman/python-project/badmoney/src/dummygw && go run ./cmd/dummygw &
```

执行测试：
```bash
bash before.sh
```

**结果**：

- 200（2次）
- 502（58次）（大部分请求失败）

共60次

### 4. 验证解决方案

```bash
bash after.sh
```

- 200（60次）
- 502（0次）

共60次
