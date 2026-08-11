package runtime

import (
	"crypto/sha256"
	"encoding/hex"
	"time"
)

// RunStatus 是 run 的状态。
type RunStatus string

const (
	StatusCreated     RunStatus = "created"
	StatusPlanning    RunStatus = "planning"
	StatusExecuting   RunStatus = "executing"
	StatusWaitingTool RunStatus = "waiting_tool"
	StatusPaused      RunStatus = "paused"

	// 以下三个是终态（吸收态），不可迁出。
	StatusCompleted RunStatus = "completed"
	StatusFailed    RunStatus = "failed"
	StatusCancelled RunStatus = "cancelled"
)

// IsTerminal 报告该状态是否为终态。
func (s RunStatus) IsTerminal() bool {
	switch s {
	case StatusCompleted, StatusFailed, StatusCancelled:
		return true
	}
	return false
}

// ExecState 是执行层状态（L2）：高频变更、体积小、需强一致。
type ExecState struct {
	Status     RunStatus `json:"status"`
	Step       int       `json:"step"`
	RetryCount int       `json:"retry_count"`
	LastError  string    `json:"last_error,omitempty"`
	// Version 是乐观锁版本号。每次成功迁移或落盘时递增。
	Version int64 `json:"version"`
}

// RunMeta 是元数据层（L3）：审计与计费用。
type RunMeta struct {
	RunID        string    `json:"run_id"`
	UserID       string    `json:"user_id,omitempty"`
	TenantID     string    `json:"tenant_id,omitempty"`
	TraceID      string    `json:"trace_id,omitempty"`
	TokensIn     int       `json:"tokens_in"`
	TokensOut    int       `json:"tokens_out"`
	CostMicro    int64     `json:"cost_micro"` // 金额用整数（微元），float 累加有精度问题
	CancelReason string    `json:"cancel_reason,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// AgentState 是一次 run 的完整状态，三层合并。
type AgentState struct {
	Meta         RunMeta       `json:"meta"`
	Exec         ExecState     `json:"exec"`
	Goal         string        `json:"goal"`
	FinalAnswer  string        `json:"final_answer,omitempty"`
	Messages     []Message     `json:"messages"`
	Observations []Observation `json:"observations"`
}

// NewState 创建一个处于 StatusCreated 的新状态。
func NewState(runID, goal string) *AgentState {
	now := time.Now().UTC()
	return &AgentState{
		Meta: RunMeta{RunID: runID, CreatedAt: now, UpdatedAt: now},
		Exec: ExecState{Status: StatusCreated, Version: 1},
		Goal: goal,
		Messages: []Message{
			{Role: RoleUser, Content: goal, CreatedAt: now},
		},
	}
}

// Snapshot 返回交给 Planner 的只读视图。
func (s *AgentState) Snapshot(specs []ToolSpec) *Context {
	return &Context{
		Goal:         s.Goal,
		Messages:     s.Messages,
		Observations: s.Observations,
		Step:         s.Exec.Step,
		ToolSpecs:    specs,
	}
}

// AddUsage 累加 token 消耗。
func (s *AgentState) AddUsage(u Usage) {
	s.Meta.TokensIn += u.In
	s.Meta.TokensOut += u.Out
	s.Meta.UpdatedAt = time.Now().UTC()
}

// TotalTokens 返回累计 token 数。
func (s *AgentState) TotalTokens() int {
	return s.Meta.TokensIn + s.Meta.TokensOut
}

// AppendObservation 把工具结果写回状态。失败的结果也要写，让模型能看到。
func (s *AgentState) AppendObservation(o Observation) {
	s.Observations = append(s.Observations, o)
	s.Messages = append(s.Messages, Message{
		Role:       RoleTool,
		Content:    observationContent(o),
		ToolCallID: o.ToolCallID,
		CreatedAt:  time.Now().UTC(),
	})
	s.Meta.UpdatedAt = time.Now().UTC()
}

func observationContent(o Observation) string {
	if o.Error != "" {
		return "ERROR: " + o.Error
	}
	return o.Output
}

// CallKey 生成 (工具名, 参数) 的稳定指纹，供停滞检测使用。
func CallKey(tc *ToolCall) string {
	h := sha256.Sum256(tc.Arguments)
	return tc.Name + ":" + hex.EncodeToString(h[:8])
}
