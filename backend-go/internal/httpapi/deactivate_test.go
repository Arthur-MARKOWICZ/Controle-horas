package httpapi_test

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestHTTP_DeactivateAndReactivate(t *testing.T) {
	handler := newServer(t).handler
	rootToken, _, rootID := registerMobile(t, handler, "deactivation-root@example.com")
	otherToken, _, _ := registerMobile(t, handler, "deactivation-other@example.com")
	createUser(t, handler, rootToken, "deactivation-sub-admin@example.com", "ADMIN", nil)
	subAdmin := loginMobile(t, handler, "deactivation-sub-admin@example.com")
	if subAdmin.Code != http.StatusOK {
		t.Fatalf("sub-admin login %d %s", subAdmin.Code, subAdmin.Body.String())
	}
	subToken := jsonObject(t, decodeEnvelope(t, subAdmin).Data)["token"].(string)
	employeeID := createUser(t, handler, subToken, "deactivation-employee@example.com", "USER", nil)
	managerID := createUser(t, handler, rootToken, "deactivation-manager@example.com", "MANAGER", nil)
	createUser(t, handler, rootToken, "deactivation-report@example.com", "USER", map[string]any{"managerId": managerID})
	employeeSession := loginMobile(t, handler, "deactivation-employee@example.com")
	employee := jsonObject(t, decodeEnvelope(t, employeeSession).Data)
	employeeToken := employee["token"].(string)
	employeeRefresh := employee["refreshToken"].(string)

	if rec := do(t, handler, http.MethodPost, "/api/users/"+employeeID+"/deactivate", nil, authHeader(otherToken)); rec.Code != http.StatusForbidden {
		t.Fatalf("other org: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(t, handler, http.MethodPost, "/api/users/"+rootID+"/deactivate", nil, authHeader(subToken)); rec.Code != http.StatusForbidden {
		t.Fatalf("parent: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(t, handler, http.MethodPost, "/api/users/"+rootID+"/deactivate", nil, authHeader(rootToken)); rec.Code != http.StatusBadRequest {
		t.Fatalf("self: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(t, handler, http.MethodPost, "/api/users/"+managerID+"/deactivate", nil, authHeader(rootToken)); rec.Code != http.StatusConflict {
		t.Fatalf("team: %d %s", rec.Code, rec.Body.String())
	}

	deactivated := do(t, handler, http.MethodPost, "/api/users/"+employeeID+"/deactivate", nil, authHeader(rootToken))
	if deactivated.Code != http.StatusOK {
		t.Fatalf("deactivate: %d %s", deactivated.Code, deactivated.Body.String())
	}
	env := decodeEnvelope(t, deactivated)
	if env.Message != "User deactivated successfully" {
		t.Fatalf("message %q", env.Message)
	}
	if jsonObject(t, env.Data)["deactivatedAt"] == nil {
		t.Fatal("deactivatedAt missing")
	}
	if loginMobile(t, handler, "deactivation-employee@example.com").Code != http.StatusForbidden {
		t.Fatal("login of deactivated account must be 403")
	}
	me := do(t, handler, http.MethodGet, "/api/users/me", nil, authHeader(employeeToken))
	if me.Code != http.StatusForbidden || decodeEnvelope(t, me).Message != "Account is deactivated" {
		t.Fatalf("me: %d %s", me.Code, me.Body.String())
	}
	refresh := do(t, handler, http.MethodPost, "/api/auth/mobile/refresh", map[string]string{"refreshToken": employeeRefresh}, nil)
	if refresh.Code != http.StatusUnauthorized {
		t.Fatalf("refresh %d", refresh.Code)
	}
	listed := do(t, handler, http.MethodGet, "/api/users", nil, authHeader(rootToken))
	found := false
	var users []map[string]any
	if err := json.Unmarshal(decodeEnvelope(t, listed).Data, &users); err != nil {
		t.Fatal(err)
	}
	for _, user := range users {
		if user["id"] == employeeID {
			found = user["deactivatedAt"] != nil
		}
	}
	if !found {
		t.Fatal("listed user must include deactivatedAt")
	}

	reactivated := do(t, handler, http.MethodPost, "/api/users/"+employeeID+"/reactivate", nil, authHeader(rootToken))
	if reactivated.Code != http.StatusOK {
		t.Fatalf("reactivate: %d %s", reactivated.Code, reactivated.Body.String())
	}
	if jsonObject(t, decodeEnvelope(t, reactivated).Data)["deactivatedAt"] != nil {
		t.Fatal("reactivated deactivatedAt must be null")
	}
	if loginMobile(t, handler, "deactivation-employee@example.com").Code != http.StatusOK {
		t.Fatal("login after reactivate must be 200")
	}

	userToken, _, _ := registerMobile(t, handler, "plain-user-deact@example.com")
	forbidden := do(t, handler, http.MethodPost, "/api/users/"+employeeID+"/deactivate", nil, authHeader(userToken))
	if forbidden.Code != http.StatusForbidden {
		t.Fatalf("non-admin %d", forbidden.Code)
	}
}
