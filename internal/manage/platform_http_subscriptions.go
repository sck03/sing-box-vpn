package manage

import (
	"github.com/sck03/sing-box-vpn/internal/clientprofile"
	"net/http"

	"github.com/sck03/sing-box-vpn/internal/accounting"
	sub "github.com/sck03/sing-box-vpn/internal/subscription"
)

func (s *PlatformService) serveGrants(w http.ResponseWriter, r *http.Request, access panelAccess) bool {
	ctx, path := r.Context(), r.URL.Path
	admin, require, audit := access.admin, access.require, access.audit
	var err error
	if path == "/api/subscriptions/status" && r.Method == "GET" {
		if !require(admin) {
			return true
		}
		v, e := s.SubscriptionStatus(ctx)
		if e != nil {
			platformError(w, e)
		} else {
			jsonResponse(w, v)
		}
		return true
	}
	if path == "/api/clients" && r.Method == "GET" {
		jsonResponse(w, sub.Capabilities())
		return true
	}
	if path == "/api/output-profiles" && r.Method == "GET" {
		jsonResponse(w, clientprofile.Outputs())
		return true
	}
	if path == "/api/subscription-capabilities" && r.Method == "GET" {
		profile, _ := clientprofile.Lookup("sing-box")
		jsonResponse(w, Object{"schema_version": sub.SchemaVersion, "formats": sub.InputFormats(), "protocols": profile.Protocols})
		return true
	}
	if path == "/api/subscription-templates/import" && r.Method == "POST" {
		if !require(admin) {
			return true
		}
		var input sub.TemplateImport
		if err = decodeRequest(w, r, &input, 1<<20); err == nil {
			var result sub.TemplateImportResult
			result, err = sub.ImportTemplate(input)
			if err == nil {
				jsonResponse(w, result)
				return true
			}
		}
		platformError(w, err)
		return true
	}
	if path == "/api/subscription-presets" && r.Method == "GET" {
		jsonResponse(w, sub.Presets())
		return true
	}
	if path == "/api/subscriptions/actions" && r.Method == "GET" {
		if !require(admin) {
			return true
		}
		options, err := s.SubscriptionActions(ctx)
		if err != nil {
			platformError(w, err)
			return true
		}
		jsonResponse(w, options)
		return true
	}
	if path == "/api/grant-options" && r.Method == "GET" {
		if !require(admin) {
			return true
		}
		v, e := s.grantOptions(ctx, access.publicURL)
		if e != nil {
			platformError(w, e)
		} else {
			jsonResponse(w, v)
		}
		return true
	}
	if path == "/api/grants" {
		if !require(admin) {
			return true
		}
		if r.Method == "GET" {
			query, e := pageQuery(r)
			if e != nil {
				platformError(w, e)
				return true
			}
			v, e := s.Accounts.GrantPage(ctx, query.Search, query.Offset, query.Limit)
			if e != nil {
				platformError(w, e)
			} else {
				jsonResponse(w, v)
			}
			return true
		}
		if r.Method == "POST" {
			var g accounting.Grant
			if err = decodeRequest(w, r, &g, 8192); err == nil {
				if !audit("download-grant", g.ID) {
					return true
				}
				var options GrantOptions
				options, err = s.grantOptions(ctx, access.publicURL)
				if err == nil {
					var result ShareCreated
					result, err = (shareService{s.accountService(), options}).create(ctx, g)
					if err == nil {
						jsonResponse(w, result)
						return true
					}
				}
			}
			platformError(w, err)
			return true
		}
	}
	if (path == "/api/grants/revoke" || path == "/api/grants/reissue") && r.Method == "POST" {
		if !require(admin) {
			return true
		}
		var v GrantIdentity
		if err = decodeRequest(w, r, &v, 1024); err == nil {
			action := "grant-revoke"
			if path == "/api/grants/reissue" {
				action = "grant-reissue"
			}
			if !audit(action, v.ID) {
				return true
			}
			if path == "/api/grants/reissue" {
				var options GrantOptions
				options, err = s.grantOptions(ctx, access.publicURL)
				if err == nil {
					var result ShareCreated
					result, err = (shareService{s.accountService(), options}).reissue(ctx, v.ID)
					if err == nil {
						jsonResponse(w, result)
						return true
					}
				}
			} else {
				err = s.Accounts.RevokeGrant(ctx, v.ID)
			}
		}
		if err != nil {
			platformError(w, err)
		} else {
			jsonResponse(w, Object{"ok": true})
		}
		return true
	}

	return false
}
