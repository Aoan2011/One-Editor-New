// Package dap implements a Debug Adapter Protocol (DAP) client, launch.json
// discovery/expansion and launch configuration helpers for P7.
package dap

import (
	"encoding/json"
	"fmt"
)

// Request is an outgoing or reverse DAP request.
type Request struct {
	Seq       int    `json:"seq"`
	Type      string `json:"type"`
	Command   string `json:"command"`
	Arguments any    `json:"arguments,omitempty"`
}

// Response is a DAP response message.
type Response struct {
	Seq        int             `json:"seq"`
	Type       string          `json:"type"`
	RequestSeq int             `json:"requestSeq"`
	Success    bool            `json:"success"`
	Command    string          `json:"command"`
	Message    string          `json:"message,omitempty"`
	Body       json.RawMessage `json:"body,omitempty"`
}

// Event is a DAP event message.
type Event struct {
	Seq   int             `json:"seq"`
	Type  string          `json:"type"`
	Event string          `json:"event"`
	Body  json.RawMessage `json:"body,omitempty"`
}

// ExceptionBreakpointFilter describes one exception filter advertised by an
// adapter.
type ExceptionBreakpointFilter struct {
	Filter            string `json:"filter"`
	Label             string `json:"label"`
	SupportsCondition bool   `json:"supportsCondition,omitempty"`
	Default           bool   `json:"default,omitempty"`
}

// Capabilities is the subset of DAP capabilities tracked by the client.
type Capabilities struct {
	SupportsConfigurationDoneRequest  bool                        `json:"supportsConfigurationDoneRequest,omitempty"`
	SupportsFunctionBreakpoints       bool                        `json:"supportsFunctionBreakpoints,omitempty"`
	SupportsConditionalBreakpoints    bool                        `json:"supportsConditionalBreakpoints,omitempty"`
	SupportsHitConditionalBreakpoints bool                        `json:"supportsHitConditionalBreakpoints,omitempty"`
	SupportsEvaluateForHovers         bool                        `json:"supportsEvaluateForHovers,omitempty"`
	SupportsStepBack                  bool                        `json:"supportsStepBack,omitempty"`
	SupportsSetVariable               bool                        `json:"supportsSetVariable,omitempty"`
	SupportsRestartRequest            bool                        `json:"supportsRestartRequest,omitempty"`
	SupportsTerminateRequest          bool                        `json:"supportsTerminateRequest,omitempty"`
	SupportsExceptionInfoRequest      bool                        `json:"supportsExceptionInfoRequest,omitempty"`
	SupportsGotoTargetsRequest        bool                        `json:"supportsGotoTargetsRequest,omitempty"`
	SupportsCompletionsRequest        bool                        `json:"supportsCompletionsRequest,omitempty"`
	SupportsModulesRequest            bool                        `json:"supportsModulesRequest,omitempty"`
	SupportsLoadedSourcesRequest      bool                        `json:"supportsLoadedSourcesRequest,omitempty"`
	SupportsRestartFrame              bool                        `json:"supportsRestartFrame,omitempty"`
	SupportsTerminateThreadsRequest   bool                        `json:"supportsTerminateThreadsRequest,omitempty"`
	SupportsEvaluateForHoversAndWatch bool                        `json:"supportsEvaluateForHoversAndWatch,omitempty"`
	ExceptionBreakpointFilters        []ExceptionBreakpointFilter `json:"exceptionBreakpointFilters,omitempty"`
}

// Source identifies a source file.
type Source struct {
	Name             string `json:"name,omitempty"`
	Path             string `json:"path,omitempty"`
	SourceReference  int    `json:"sourceReference,omitempty"`
	PresentationHint string `json:"presentationHint,omitempty"`
	Origin           string `json:"origin,omitempty"`
}

// Breakpoint is an adapter-reported breakpoint.
type Breakpoint struct {
	ID       int     `json:"id,omitempty"`
	Verified bool    `json:"verified"`
	Message  string  `json:"message,omitempty"`
	Source   *Source `json:"source,omitempty"`
	Line     int     `json:"line,omitempty"`
	Column   int     `json:"column,omitempty"`
}

// SourceBreakpoint is a breakpoint requested by the client.
type SourceBreakpoint struct {
	Line         int    `json:"line"`
	Column       int    `json:"column,omitempty"`
	Condition    string `json:"condition,omitempty"`
	HitCondition string `json:"hitCondition,omitempty"`
	LogMessage   string `json:"logMessage,omitempty"`
}

// SetBreakpointsArguments requests source breakpoints for one file.
type SetBreakpointsArguments struct {
	Source      Source             `json:"source"`
	Breakpoints []SourceBreakpoint `json:"breakpoints"`
}

// SetBreakpointsResponse lists the adapter's resolved breakpoints.
type SetBreakpointsResponse struct {
	Breakpoints []Breakpoint `json:"breakpoints"`
}

// Thread is a debuggee thread.
type Thread struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// StackFrame is one frame of a thread's call stack.
type StackFrame struct {
	ID                          int     `json:"id"`
	Name                        string  `json:"name"`
	Source                      *Source `json:"source,omitempty"`
	Line                        int     `json:"line"`
	Column                      int     `json:"column"`
	EndLine                     int     `json:"endLine,omitempty"`
	EndColumn                   int     `json:"endColumn,omitempty"`
	InstructionPointerReference string  `json:"instructionPointerReference,omitempty"`
	PresentationHint            string  `json:"presentationHint,omitempty"`
}

// StackTraceResponse is a thread call stack.
type StackTraceResponse struct {
	StackFrames []StackFrame `json:"stackFrames"`
	TotalFrames int          `json:"totalFrames,omitempty"`
}

// Scope is one variable scope of a stack frame.
type Scope struct {
	Name               string  `json:"name"`
	VariablesReference int     `json:"variablesReference"`
	NamedVariables     int     `json:"namedVariables,omitempty"`
	IndexedVariables   int     `json:"indexedVariables,omitempty"`
	Expensive          bool    `json:"expensive,omitempty"`
	Source             *Source `json:"source,omitempty"`
}

// ScopesResponse lists a frame's scopes.
type ScopesResponse struct {
	Scopes []Scope `json:"scopes"`
}

// Variable is one variable (possibly expandable).
type Variable struct {
	Name               string `json:"name"`
	Value              string `json:"value"`
	Type               string `json:"type,omitempty"`
	VariablesReference int    `json:"variablesReference,omitempty"`
	NamedVariables     int    `json:"namedVariables,omitempty"`
	IndexedVariables   int    `json:"indexedVariables,omitempty"`
	EvaluateName       string `json:"evaluateName,omitempty"`
	MemoryReference    string `json:"memoryReference,omitempty"`
	DeclaredType       string `json:"declaredType,omitempty"`
}

// VariablesResponse lists variables for a reference.
type VariablesResponse struct {
	Variables []Variable `json:"variables"`
}

// EvaluateResponse is an expression evaluation result.
type EvaluateResponse struct {
	Result             string `json:"result"`
	Type               string `json:"type,omitempty"`
	VariablesReference int    `json:"variablesReference,omitempty"`
	NamedVariables     int    `json:"namedVariables,omitempty"`
	IndexedVariables   int    `json:"indexedVariables,omitempty"`
	MemoryReference    string `json:"memoryReference,omitempty"`
}

// ContinueResponse reports whether all threads continue.
type ContinueResponse struct {
	AllThreadsContinued bool `json:"allThreadsContinued,omitempty"`
}

// InitializeArguments is sent with the initialize request.
type InitializeArguments struct {
	ClientID                      string `json:"clientID,omitempty"`
	ClientName                    string `json:"clientName,omitempty"`
	AdapterID                     string `json:"adapterID"`
	Locale                        string `json:"locale,omitempty"`
	LinesStartAt1                 bool   `json:"linesStartAt1"`
	ColumnsStartAt1               bool   `json:"columnsStartAt1"`
	PathFormat                    string `json:"pathFormat"`
	SupportsRunInTerminalRequest  bool   `json:"supportsRunInTerminalRequest,omitempty"`
	SupportsStartDebuggingRequest bool   `json:"supportsStartDebuggingRequest,omitempty"`
	SupportsVariableType          bool   `json:"supportsVariableType,omitempty"`
	SupportsVariablePaging        bool   `json:"supportsVariablePaging,omitempty"`
	SupportsMemoryReferences      bool   `json:"supportsMemoryReferences,omitempty"`
	SupportsProgressReporting     bool   `json:"supportsProgressReporting,omitempty"`
	SupportsInvalidatedEvent      bool   `json:"supportsInvalidatedEvent,omitempty"`
	SupportsEvaluateForHovers     bool   `json:"supportsEvaluateForHovers,omitempty"`
	SupportsCompletionsRequest    bool   `json:"supportsCompletionsRequest,omitempty"`
}

// StoppedEventBody is the body of a stopped event.
type StoppedEventBody struct {
	Reason            string `json:"reason"`
	Description       string `json:"description,omitempty"`
	ThreadID          int    `json:"threadId,omitempty"`
	PreserveFocusHint bool   `json:"preserveFocusHint,omitempty"`
	Text              string `json:"text,omitempty"`
	AllThreadsStopped bool   `json:"allThreadsStopped,omitempty"`
	HitBreakpointIDs  []int  `json:"hitBreakpointIds,omitempty"`
}

// OutputEventBody is the body of an output event.
type OutputEventBody struct {
	Category           string  `json:"category,omitempty"`
	Output             string  `json:"output"`
	VariablesReference int     `json:"variablesReference,omitempty"`
	Source             *Source `json:"source,omitempty"`
	Line               int     `json:"line,omitempty"`
	Column             int     `json:"column,omitempty"`
}

// BreakpointEventBody is the body of a breakpoint event.
type BreakpointEventBody struct {
	Reason     string     `json:"reason"`
	Breakpoint Breakpoint `json:"breakpoint"`
}

// ThreadEventBody is the body of a thread event.
type ThreadEventBody struct {
	Reason   string `json:"reason"`
	ThreadID int    `json:"threadId"`
}

// TerminatedEventBody is the body of a terminated event.
type TerminatedEventBody struct {
	Restart any `json:"restart,omitempty"`
}

// DecodeEventBody decodes an event body into T.
func DecodeEventBody[T any](ev Event) (T, bool) {
	var out T
	if len(ev.Body) == 0 {
		return out, false
	}
	if err := json.Unmarshal(ev.Body, &out); err != nil {
		return out, false
	}
	return out, true
}

func decodeResponseBody(resp *Response, out any) error {
	if resp == nil || len(resp.Body) == 0 || out == nil {
		return nil
	}
	if err := json.Unmarshal(resp.Body, out); err != nil {
		return fmt.Errorf("dap: decode response body: %w", err)
	}
	return nil
}
