package main

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os/exec"
	"runtime"
	"strconv"

	"github.com/sagernet/sing-box/daemon"
	E "github.com/sagernet/sing/common/exceptions"
	F "github.com/sagernet/sing/common/format"
)

const vpnCallbackPage = `<!DOCTYPE html>
<html lang="en">
<head><meta charset="utf-8"><title>single sign-on</title></head>
<body style="font-family:system-ui,sans-serif;text-align:center;margin-top:4em">
<h3>Single sign-on completed</h3>
<p>You may close this tab and return to the terminal.</p>
</body>
</html>
`

func (v *vpnCommand) collectBrowserResult(prompter *authPrompter, request *daemon.VPNBrowserRequest) (*daemon.VPNBrowserResult, bool, error) {
	switch mode := request.Mode.(type) {
	case *daemon.VPNBrowserRequest_Callback:
		target, err := parseVPNCallbackTarget(mode.Callback.Prefixes, v.callbackPort)
		if err != nil {
			return nil, false, err
		}
		finalURL, err := runVPNCallbackListener(prompter, target, request.Url)
		if err != nil {
			return nil, false, err
		}
		return &daemon.VPNBrowserResult{FinalURL: finalURL}, false, nil
	case *daemon.VPNBrowserRequest_Cookies:
		return promptVPNBrowserCookies(prompter, request.Url, mode.Cookies)
	case *daemon.VPNBrowserRequest_Headers:
		return nil, false, E.New("use the sing-box desktop application for single sign-on with HTTP response headers")
	default:
		return nil, false, E.New("unsupported browser authentication mode")
	}
}

type vpnCallbackTarget struct {
	scheme string
	host   string
	port   string
}

func (t vpnCallbackTarget) resolve(requestURI string) string {
	return t.scheme + "://" + net.JoinHostPort(t.host, t.port) + requestURI
}

func parseVPNCallbackTarget(prefixes []string, callbackPort uint16) (vpnCallbackTarget, error) {
	var target vpnCallbackTarget
	for _, prefix := range prefixes {
		parsed, err := url.Parse(prefix)
		if err != nil || !isLoopbackHost(parsed.Hostname()) {
			return target, E.New("callback URL prefix is not on loopback: ", prefix)
		}
		if target.scheme == "" {
			target.scheme = parsed.Scheme
			target.host = parsed.Hostname()
		}
		if target.port == "" {
			target.port = parsed.Port()
		}
	}
	if target.port == "" {
		target.port = strconv.Itoa(int(callbackPort))
	}
	return target, nil
}

func runVPNCallbackListener(prompter *authPrompter, target vpnCallbackTarget, loginURL string) (string, error) {
	listener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", target.port))
	if err != nil {
		return "", E.New("cannot listen on 127.0.0.1:", target.port, ": ", err.Error(), "; pass --callback-port")
	}
	defer listener.Close()
	writeAuthLine("Complete single sign-on in your browser; this command finishes automatically.")
	writeAuthLine("")
	writeAuthLine("  listening on  " + target.resolve("/"))
	writeAuthLine("  url           " + loginURL)
	writeAuthLine("")
	confirmed, err := prompter.promptConfirm("Open it now? [Y/n] ")
	if err != nil {
		return "", err
	}
	if !confirmed {
		writeAuthLine("waiting for the callback...")
	} else {
		openErr := openURLInBrowser(loginURL)
		if openErr != nil {
			writeAuthLine("failed to open the default browser: " + openErr.Error())
			writeAuthLine("waiting for the callback...")
		} else {
			writeAuthLine("opened in the default browser; waiting for the callback...")
		}
	}
	requestURIs := make(chan string, 1)
	server := &http.Server{Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		select {
		case requestURIs <- request.RequestURI:
		default:
		}
		writer.Header().Set("Content-Type", "text/html; charset=utf-8")
		writer.Header().Set("Connection", "close")
		writer.WriteHeader(http.StatusOK)
		writer.Write([]byte(vpnCallbackPage))
	})}
	go func() {
		_ = server.Serve(listener)
	}()
	defer server.Close()
	select {
	case requestURI := <-requestURIs:
		writeAuthLine("received callback")
		return target.resolve(requestURI), nil
	case <-prompter.ctx.Done():
		return "", context.Cause(prompter.ctx)
	}
}

func promptVPNBrowserCookies(prompter *authPrompter, loginURL string, request *daemon.VPNBrowserCookies) (*daemon.VPNBrowserResult, bool, error) {
	writeAuthLine("This single sign-on must be completed manually.")
	writeAuthLine("")
	writeAuthLine(" 1. Open this URL in any browser:")
	writeAuthLine("      " + loginURL)
	if request.FinalURL != "" {
		writeAuthLine(" 2. Sign in and wait for the browser to reach:")
		writeAuthLine("      " + request.FinalURL)
	} else {
		writeAuthLine(" 2. Sign in to the VPN gateway.")
	}
	writeAuthLine(" 3. Open Developer Tools (F12) > Application > Cookies and enter")
	writeAuthLine("    each requested cookie value for that site.")
	writeAuthLine("")
	var cookies []*daemon.VPNBrowserCookie
	for index, name := range request.Names {
		allowEarlyCookie := index == 0 && len(request.EarlyNames) > 0
		prompt := `Cookie "` + name + `": `
		if allowEarlyCookie {
			prompt = `Cookie "` + name + `" (or "!" if the page reported an error): `
		}
		for {
			value, err := prompter.read(prompt, true)
			if err != nil {
				return nil, false, err
			}
			if allowEarlyCookie && value == "!" {
				earlyCookie, earlyErr := promptVPNEarlyCookie(prompter, request.EarlyNames[0])
				if earlyErr != nil {
					return nil, false, earlyErr
				}
				return &daemon.VPNBrowserResult{Cookies: []*daemon.VPNBrowserCookie{earlyCookie}}, true, nil
			}
			if value == "" {
				writeAuthLine("cookie value must not be empty")
				continue
			}
			cookies = append(cookies, &daemon.VPNBrowserCookie{Name: name, Value: value})
			break
		}
	}
	if len(cookies) == 1 {
		writeAuthLine("submitting 1 cookie")
	} else {
		writeAuthLine(F.ToString("submitting ", len(cookies), " cookies"))
	}
	return &daemon.VPNBrowserResult{FinalURL: request.FinalURL, Cookies: cookies}, false, nil
}

func promptVPNEarlyCookie(prompter *authPrompter, name string) (*daemon.VPNBrowserCookie, error) {
	for {
		value, err := prompter.read(`Error cookie "`+name+`": `, true)
		if err != nil {
			return nil, err
		}
		if value == "" {
			writeAuthLine("cookie value must not be empty")
			continue
		}
		return &daemon.VPNBrowserCookie{Name: name, Value: value}, nil
	}
}

func isLoopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	address, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	return address.IsLoopback()
}

func warnPlaintextAPIConnection() {
	parsed, err := url.Parse(commandAPIServerURL)
	if err != nil || parsed.Scheme == "https" || isLoopbackHost(parsed.Hostname()) {
		return
	}
	writeAuthLine("warning: submitting single sign-on credentials over a plaintext API connection")
}

func openURLInBrowser(target string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", target).Start()
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", target).Start()
	default:
		return exec.Command("xdg-open", target).Start()
	}
}

func (v *vpnCommand) promptOpenURL(prompter *authPrompter, challenge *daemon.VPNAuthChallenge) error {
	var target string
	code := challenge.DeviceCode
	if challenge.LocalURL != "" && (code == nil || !v.device) {
		target = challenge.LocalURL
		writeAuthLine("Complete authentication in a browser on this device:")
		writeAuthLine("")
		writeAuthLine("  " + challenge.LocalURL)
		writeAuthLine("")
	}
	switch {
	case code != nil:
		if target == "" {
			target = code.Url
			writeAuthLine("Complete authentication in a browser on any device:")
		} else {
			writeAuthLine("Or in a browser on any device:")
		}
		writeAuthLine("")
		writeAuthLine("  " + code.Url)
		if code.UserCode != "" {
			writeAuthLine("  code: " + code.UserCode)
		}
		writeAuthLine("")
	case target == "":
		target = challenge.GetOpenURL()
		writeAuthLine("Complete authentication in your browser:")
		writeAuthLine("")
		writeAuthLine("  " + target)
		writeAuthLine("")
	}
	if authInputIsTerminal {
		confirmed, err := prompter.promptConfirm("Open it now? [Y/n] ")
		if err != nil {
			return err
		}
		if confirmed {
			openErr := openURLInBrowser(target)
			if openErr != nil {
				writeAuthLine("failed to open the default browser: " + openErr.Error())
			}
		}
	}
	writeAuthLine("waiting for the server" + remainingSuffix(challenge))
	return nil
}
