package command

import (
	"net/http"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/dto"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/command"
	domainerrors "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/errors"

	"github.com/gin-gonic/gin"
)

// shellScanLimit bounds how far back the status read looks for a shell command.
// The device's shell history is short, and a large limit would turn a status poll
// into a table scan.
const shellScanLimit = 50

// shellToggleRequest is the body of POST /v1/device/:imei/shell.
//
// A pointer so "enabled" is required: a missing field must not read as "false".
//
//nolint:govet // fieldalignment: one field, matches the JSON shape.
type shellToggleRequest struct {
	Enabled *bool `json:"enabled"`
	// Code is the one-time pairing code from the Wireless debugging dialog. It is
	// carried to the device in the command args and never stored server-side.
	Code string `json:"code,omitempty"`
	// Host overrides mDNS discovery with an explicit ip or ip:port.
	Host string `json:"host,omitempty"`
}

// shellStatus is the response of both shell endpoints: what was asked for and
// what the device last reported.
//
//nolint:govet // fieldalignment: ordered for the JSON document.
type shellStatus struct {
	DispatchID    string `json:"dispatchId,omitempty"`
	Command       string `json:"command,omitempty"`
	Enabled       bool   `json:"enabled"`
	State         string `json:"state"`
	Status        string `json:"status,omitempty"`
	Result        string `json:"result,omitempty"`
	FailureReason string `json:"failureReason,omitempty"`
	CreatedAt     int64  `json:"createdAt,omitempty"`
	CompletedAt   int64  `json:"completedAt,omitempty"`
	Delivery      string `json:"delivery,omitempty"`
	ServerTime    int64  `json:"serverTime"`
}

// HandleShell handles POST /v1/device/:imei/shell.
// @Summary      Toggle shell on a device
// @Description  Dispatches SHELL_ENABLE or SHELL_DISABLE. The device installs the on-demand runtime assets (gVisor, the shell CLI and the engine) and reports back; poll GET /device/{imei}/shell for the state.
// @Tags         shell
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        imei  path  string  true  "device IMEI"
// @Param        body  body  shellToggleRequest  true  "shell toggle"
// @Success      202  {object}  shellStatus  "dispatch accepted"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      404  {object}  openapi.ErrorResponse  "device not found"
// @Router       /device/{imei}/shell [post]
func (h *ExecuteHandler) HandleShell(c *gin.Context) {
	imei := c.Param("imei")
	if imei == "" {
		_ = c.Error(domainerrors.NewServerError(domainerrors.CodeValidationFailed, "device imei required"))
		return
	}
	if err := dto.ValidateDeviceID(imei); err != nil {
		_ = c.Error(domainerrors.NewServerError(domainerrors.CodeValidationFailed, "invalid device id"))
		return
	}

	orgID := middleware.GetOrganizationID(c)
	if orgID == "" {
		_ = c.Error(domainerrors.NewServerError(domainerrors.CodeValidationFailed, "organization context required"))
		return
	}
	if err := h.verifyDeviceInOrganization(c.Request.Context(), imei, orgID); err != nil {
		_ = c.Error(domainerrors.NewServerError(domainerrors.CodeResourceNotFound, "device not found"))
		return
	}

	var body shellToggleRequest
	if err := c.ShouldBindJSON(&body); err != nil || body.Enabled == nil {
		_ = c.Error(domainerrors.NewServerError(domainerrors.CodeValidationFailed, "enabled (true or false) is required"))
		return
	}

	commandName := command.TypeShellDisable
	state := "disabling"
	if *body.Enabled {
		commandName = command.TypeShellEnable
		state = "pairing"
	}

	req := commandRequest{
		Command: commandName,
		Args: map[string]interface{}{
			"enabled": *body.Enabled,
			"code":    body.Code,
			"host":    body.Host,
		},
	}

	// The same risk gate as the generic command route: enabling the shell is a
	// capability escalation, so it is classified, not waved through.
	if !h.authorizeCommand(c, req, imei) {
		return
	}

	cmdResp, frame, err := h.sendCommandAndBuildFrame(c, imei, req)
	if err != nil {
		return
	}

	delivery := h.deliverCommand(c, imei, frame, cmdResp)

	user := middleware.GetUserFromContext(c)
	actorType, actorEmail := "user", ""
	if user != nil {
		actorEmail = user.Email
	}

	h.audit.CommandExecuted(c.Request.Context(), audit.CommandExecutedEvent{
		UserID:     userIDFromContext(c),
		DeviceID:   imei,
		Command:    commandName,
		DispatchID: cmdResp.DispatchID,
		IPAddress:  c.ClientIP(),
		UserAgent:  c.Request.UserAgent(),
		TraceID:    middleware.GetTraceID(c),
		RiskTier:   string(command.LookupRiskProfile(commandName).Tier),
		Result:     audit.ResultSuccess,
		ActorType:  actorType,
		ActorEmail: actorEmail,
		NewValue:   delivery,
	})

	c.JSON(http.StatusAccepted, shellStatus{
		DispatchID: cmdResp.DispatchID,
		Command:    commandName,
		Enabled:    *body.Enabled,
		State:      state,
		Status:     string(command.StatusPending),
		Delivery:   delivery,
		ServerTime: time.Now().Unix(),
	})
}

// GetShell handles GET /v1/device/:imei/shell.
// @Summary      Shell state on a device
// @Description  The latest shell command for the device: provisioning, ready, failed or disabled, with the device's own result text.
// @Tags         shell
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        imei  path  string  true  "device IMEI"
// @Success      200  {object}  shellStatus  "state"
// @Failure      404  {object}  openapi.ErrorResponse  "device not found"
// @Router       /device/{imei}/shell [get]
func (h *ExecuteHandler) GetShell(c *gin.Context) {
	imei := c.Param("imei")
	orgID := middleware.GetOrganizationID(c)
	if orgID == "" {
		_ = c.Error(domainerrors.NewServerError(domainerrors.CodeValidationFailed, "organization context required"))
		return
	}
	if err := h.verifyDeviceInOrganization(c.Request.Context(), imei, orgID); err != nil {
		_ = c.Error(domainerrors.NewServerError(domainerrors.CodeResourceNotFound, "device not found"))
		return
	}

	cmds, err := h.commandService.CommandRepo().FindByDeviceID(c.Request.Context(), imei, shellScanLimit)
	if err != nil {
		h.log.Error("failed to read shell command history", "error", err, "deviceId", imei)
		_ = c.Error(domainerrors.NewServerError(domainerrors.CodeInternalServerError, "failed to read shell state"))
		return
	}

	if latest := latestShellCommand(cmds); latest != nil {
		c.JSON(http.StatusOK, shellStatusFromCommand(latest))

		return
	}

	c.JSON(http.StatusOK, shellStatus{
		Enabled:    false,
		State:      "idle",
		ServerTime: time.Now().Unix(),
	})
}

// latestShellCommand returns the most recent shell command, or nil.
// FindByDeviceID orders newest first, so the first match is the latest.
func latestShellCommand(cmds []*command.Command) *command.Command {
	for _, cmd := range cmds {
		if cmd == nil {
			continue
		}
		switch cmd.Command {
		case command.TypeShellEnable, command.TypeShellDisable, command.TypeShellStatus:
			return cmd
		}
	}

	return nil
}

// statusFromCommand maps a command record to the operator-facing state.
//
// The mapping is the point of the endpoint: "delivered" is "the device has it and is
// working", not "done", and only a completed SHELL_ENABLE means shell is ready.
func shellStatusFromCommand(cmd *command.Command) shellStatus {
	enabled := cmd.Command == command.TypeShellEnable

	state := "pending"
	switch cmd.Status {
	case command.StatusDelivered:
		if enabled {
			state = "pairing"
		} else {
			state = "disabling"
		}
	case command.StatusCompleted:
		if enabled {
			state = "ready"
		} else {
			state = "disabled"
		}
	case command.StatusFailed:
		state = "failed"
	case command.StatusCancelled:
		state = "cancelled"
	case command.StatusPending:
		if enabled {
			state = "pairing"
		} else {
			state = "disabling"
		}
	}

	created := int64(0)
	if !cmd.CreatedAt.IsZero() {
		created = cmd.CreatedAt.Unix()
	}
	completed := int64(0)
	if cmd.CompletedAt != nil {
		completed = *cmd.CompletedAt
	}

	return shellStatus{
		DispatchID:    cmd.DispatchID,
		Command:       cmd.Command,
		Enabled:       enabled,
		State:         state,
		Status:        string(cmd.Status),
		Result:        cmd.Result,
		FailureReason: cmd.FailureReason,
		CreatedAt:     created,
		CompletedAt:   completed,
		ServerTime:    time.Now().Unix(),
	}
}
