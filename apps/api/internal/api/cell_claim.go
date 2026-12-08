package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// cellClaimReply carries a claim answer between the control plane and a cell:
// the service's result, or the domain error it refused with.
type cellClaimReply struct {
	Init   *service.ClaimInitResult   `json:"init,omitempty"`
	Status *service.ClaimStatusResult `json:"status,omitempty"`
	Error  *cellClaimError            `json:"error,omitempty"`
}

type cellClaimError struct {
	Code    string          `json:"code"`
	Message string          `json:"message"`
	Details json.RawMessage `json:"details,omitempty"`
}

// CellClaimAnswerer answers a cell's claim questions from the control
// plane's claim service, which keeps claims next to the projects' registry
// entries, and writes a cell's word on a project's name and origins into its
// entry (D94).
func CellClaimAnswerer(claims service.ClaimService, projects service.ProjectService) cell.ClaimAnswerer {
	registry, _ := projects.(service.ProjectRegistry)
	return func(ctx context.Context, q cell.ClaimQuestion) (int, []byte) {
		var reply cellClaimReply
		var err error
		switch q.Op {
		case "init":
			reply.Init, err = claims.Init(ctx, q.ProjectID, q.SecretHash)
		case "status":
			reply.Status, err = claims.Status(ctx, q.ProjectID, q.ChallengeID, q.SecretHash)
		case "describe":
			if registry == nil {
				err = errors.New("the control plane keeps no project registry")
				break
			}
			err = registry.Describe(ctx, q.ProjectID, q.Name, q.Origins)
		default:
			err = fmt.Errorf("unknown claim op %q", q.Op)
		}
		if err != nil {
			de, ok := errors.AsType[domain.Error](err)
			if !ok || domain.IsServerFault(err) {
				slog.ErrorContext(ctx, "cell: claim question failed", slog.Any("err", err))
				return http.StatusServiceUnavailable, []byte(`{"code":"cell.claim_failed","message":"the claim could not be answered"}`)
			}
			details, _ := json.Marshal(de.Details)
			reply = cellClaimReply{Error: &cellClaimError{Code: de.Code, Message: de.Message, Details: details}}
		}
		body, _ := json.Marshal(reply)
		return http.StatusOK, body
	}
}

// RemoteClaims is a cell's claim service: the cell checks the project
// secret, then the control plane starts and reads the claim. Completing a
// claim (a platform session) and its window (public) are the control
// plane's own requests and never reach a cell's claim service remotely.
func RemoteClaims(local service.ClaimService, rt *cell.Runtime) service.ClaimService {
	return remoteClaims{ClaimService: local, cell: rt}
}

type remoteClaims struct {
	service.ClaimService
	cell *cell.Runtime
}

func (c remoteClaims) Init(ctx context.Context, projectID, secretHash string) (*service.ClaimInitResult, error) {
	reply, err := askClaim(ctx, c.cell, cell.ClaimQuestion{Op: "init", ProjectID: projectID, SecretHash: secretHash})
	if err != nil {
		return nil, err
	}
	return reply.Init, nil
}

func (c remoteClaims) Status(ctx context.Context, projectID, challengeID, secretHash string) (*service.ClaimStatusResult, error) {
	reply, err := askClaim(ctx, c.cell, cell.ClaimQuestion{Op: "status", ProjectID: projectID, ChallengeID: challengeID, SecretHash: secretHash})
	if err != nil {
		return nil, err
	}
	return reply.Status, nil
}

func askClaim(ctx context.Context, rt *cell.Runtime, q cell.ClaimQuestion) (cellClaimReply, error) {
	status, body, err := rt.AskClaim(ctx, q)
	if err != nil {
		return cellClaimReply{}, domain.ErrInternal(err).WithMessage("the control plane did not answer the claim")
	}
	var reply cellClaimReply
	if status != http.StatusOK || json.Unmarshal(body, &reply) != nil {
		return cellClaimReply{}, domain.ErrInternal(fmt.Errorf("claim %s answered %d", q.Op, status)).WithMessage("the control plane did not answer the claim")
	}
	if e := reply.Error; e != nil {
		return cellClaimReply{}, claimErrorFromWire(*e)
	}
	if (q.Op == "init" && reply.Init == nil) || (q.Op == "status" && reply.Status == nil) {
		return cellClaimReply{}, domain.ErrInternal(fmt.Errorf("claim %s answered nothing", q.Op))
	}
	return reply, nil
}

// claimErrorFromWire rebuilds the control plane's refusal, with the typed
// details the handlers read (the already-claimed conflict's team and URL).
func claimErrorFromWire(e cellClaimError) error {
	out := domain.Error{Code: e.Code, Message: e.Message}
	if e.Code == domain.ErrProjectAlreadyClaimed().Code {
		var d domain.ClaimConflictDetails
		if json.Unmarshal(e.Details, &d) == nil {
			out.Details = d
		}
	} else if len(e.Details) > 0 && string(e.Details) != "null" {
		var d any
		if json.Unmarshal(e.Details, &d) == nil {
			out.Details = d
		}
	}
	return out
}
