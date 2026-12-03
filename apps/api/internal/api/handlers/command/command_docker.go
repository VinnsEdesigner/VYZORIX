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

// dockerScanLimit bounds how far back the status read looks for a docker command.
// The device's docker history is short, and a large limit would turn a status poll
// into a table scan.
const dockerScanLimit = 50

// dockerToggleRequest is the body of POST /v1/device/:imei/docker.
//
// A pointer so "enabled" is required: a missing field must not read as "false".
//
//nolint:govet // fieldalignment: one field, matches the JSON shape.
type dockerToggleRequest struct {
	Enabled *bool `json:"enabled"`
}

// dockerStatus is the response of both docker endpoints: what was asked for and
// what the device last reported.
//
//nolint:govet // fieldalignment: ordered for the JSON document.
type dockerStatus struct {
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

// HandleDocker handles POST /v1/device/:imei/docker.
// @Summary      Toggle docker on a device
// @Description  Dispatches DOCKER_ENABLE or DOCKER_DISABLE. The device installs the on-demand runtime assets (gVisor, the docker CLI and the engine) and reports back; poll GET /device/{imei}/docker for the state.
// @Tags         docker
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        imei  path  string  true  "device IMEI"
// @Param        body  body  dockerToggleRequest  true  "docker toggle"
// @Success      202  {object}  dockerStatus  "dispatch accepted"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      404  {object}  openapi.ErrorResponse  "device not found"
// @Router       /device/{imei}/docker [post]
func (h *ExecuteHandler) HandleDocker(c *gin.Context) {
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

	var body dockerToggleRequest
	if err := c.ShouldBindJSON(&body); err != nil || body.Enabled == nil {
		_ = c.Error(domainerrors.NewServerError(domainerrors.CodeValidationFailed, "enabled (true or false) is required"))
		return
	}

	commandName := command.TypeDockerDisable
	state := "disabling"
	if *body.Enabled {
		commandName = command.TypeDockerEnable
		state = "provisioning"
	}

	req := commandRequest{
		Command: commandName,
		Args:    map[string]interface{}{"enabled": *body.Enabled},
	}

	// The same risk gate as the generic command route: enabling downloads and
	// installs software, so it is classified, not waved through.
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

	c.JSON(http.StatusAccepted, dockerStatus{
		DispatchID: cmdResp.DispatchID,
		Command:    commandName,
		Enabled:    *body.Enabled,
		State:      state,
		Status:     string(command.StatusPending),
		Delivery:   delivery,
		ServerTime: time.Now().Unix(),
	})
}

// GetDocker handles GET /v1/device/:imei/docker.
// @Summary      Docker state on a device
// @Description  The latest docker command for the device: provisioning, ready, failed or disabled, with the device's own result text.
// @Tags         docker
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        imei  path  string  true  "device IMEI"
// @Success      200  {object}  dockerStatus  "state"
// @Failure      404  {object}  openapi.ErrorResponse  "device not found"
// @Router       /device/{imei}/docker [get]
func (h *ExecuteHandler) GetDocker(c *gin.Context) {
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

	cmds, err := h.commandService.CommandRepo().FindByDeviceID(c.Request.Context(), imei, dockerScanLimit)
	if err != nil {
		h.log.Error("failed to read docker command history", "error", err, "deviceId", imei)
		_ = c.Error(domainerrors.NewServerError(domainerrors.CodeInternalServerError, "failed to read docker state"))
		return
	}

	if latest := latestDockerCommand(cmds); latest != nil {
		c.JSON(http.StatusOK, statusFromCommand(latest))

		return
	}

	c.JSON(http.StatusOK, dockerStatus{
		Enabled:    false,
		State:      "idle",
		ServerTime: time.Now().Unix(),
	})
}

// latestDockerCommand returns the most recent docker command, or nil.
// FindByDeviceID orders newest first, so the first match is the latest.
func latestDockerCommand(cmds []*command.Command) *command.Command {
	for _, cmd := range cmds {
		if cmd == nil {
			continue
		}
		switch cmd.Command {
		case command.TypeDockerEnable, command.TypeDockerDisable, command.TypeDockerStatus:
			return cmd
		}
	}

	return nil
}

// statusFromCommand maps a command record to the operator-facing state.
//
// The mapping is the point of the endpoint: "delivered" is "the device has it and is
// working", not "done", and only a completed DOCKER_ENABLE means docker is ready.
func statusFromCommand(cmd *command.Command) dockerStatus {
	enabled := cmd.Command == command.TypeDockerEnable

	state := "pending"
	switch cmd.Status {
	case command.StatusDelivered:
		if enabled {
			state = "provisioning"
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
		state = "pending"
	}

	created := int64(0)
	if !cmd.CreatedAt.IsZero() {
		created = cmd.CreatedAt.Unix()
	}
	completed := int64(0)
	if cmd.CompletedAt != nil {
		completed = *cmd.CompletedAt
	}

	return dockerStatus{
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
