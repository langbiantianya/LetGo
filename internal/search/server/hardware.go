// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package server

import "runtime"

const (
	fallbackMemoryBytes = 4 << 30
	maxMemoryGiB        = 64
)

// hardwareProfile 是计算默认并发参数所需的机器资源快照。
type hardwareProfile struct {
	CPUs        int
	MemoryBytes uint64
}

// detectHardware 读取当前机器的逻辑 CPU 数与物理内存；内存探测失败时为 0，
// 由 deriveResourceDefaults 使用保守的回退值。
func detectHardware() hardwareProfile {
	cpus := runtime.NumCPU()
	if cpus < 1 {
		cpus = 1
	}
	return hardwareProfile{CPUs: cpus, MemoryBytes: totalMemoryBytes()}
}

// deriveResourceDefaults 按 CPU 与内存计算搜索子进程的保守默认资源参数：
// 搜索是后台附加功能，大部分整机资源必须留给系统和用户使用。采样与抓取
// 并发只取逻辑 CPU 的约 1/4（RSS 约 1/8），内存同样按 1/4 / 1/8 约束，
// 并设置较低上限：采样 1–4、元数据 worker 2–16、RSS worker 1–8。
// 这些值只在启动时计算，不写回配置文件；search-config.json 中显式配置的
// 非零值始终优先。
func deriveResourceDefaults(cpus int, memoryBytes uint64) (samplers, metaWorkers, feedWorkers int) {
	if cpus < 1 {
		cpus = 1
	}
	if memoryBytes == 0 {
		memoryBytes = fallbackMemoryBytes
	}
	memGiB := int(memoryBytes >> 30)
	if memGiB < 1 {
		memGiB = 1
	}
	if memGiB > maxMemoryGiB {
		memGiB = maxMemoryGiB
	}
	samplers = clampInt(cpus/4, 1, 4)
	metaWorkers = minInt(clampInt(cpus/4, 2, 16), clampInt(memGiB/4, 2, 16))
	feedWorkers = minInt(clampInt(cpus/8, 1, 8), clampInt(memGiB/8, 1, 8))
	return samplers, metaWorkers, feedWorkers
}

func clampInt(v, low, high int) int {
	if v < low {
		return low
	}
	if v > high {
		return high
	}
	return v
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
