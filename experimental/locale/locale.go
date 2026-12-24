package locale

import (
	"context"
	"strings"
	"sync/atomic"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing/common"

	"golang.org/x/text/language"
)

var (
	locales = []*Locale{
		defaultLocale, localeAR, localeBG, localeBN, localeCA, localeCS, localeDA, localeDE,
		localeEL, localeES, localeES419, localeFA, localeFI, localeFR, localeFRCA, localeGU,
		localeHE, localeHI, localeHR, localeHU, localeID, localeIT, localeJA, localeKK,
		localeKN, localeKO, localeLT, localeML, localeMR, localeMS, localeNB, localeNL,
		localeOR, localePA, localePL, localePTBR, localePTPT, localeRO, localeRU, localeSK,
		localeSL, localeSV, localeTA, localeTE, localeTH, localeTR, localeUK, localeUR,
		localeVI, localeZHHK, localeZHHans, localeZHHant,
	}
	localeMatcher = language.NewMatcher(common.Map(locales, func(locale *Locale) language.Tag {
		return language.MustParse(locale.Locale)
	}), language.PreferSameScript(true))
	current atomic.Pointer[Locale]
)

type Locale struct {
	Locale                  string
	DeprecatedMessage       string
	DeprecatedMessageNoLink string
	InsecureFeatureMessage  string
	ExternalPathFeature     string
	TailscaleInitializing   string
	TailscaleInUse          string
	TailscaleNeedsLogin     string
	TailscaleNeedsApproval  string
	TailscaleStopped        string
	TailscaleStarting       string
	TailscaleRunning        string
	TaildropReceiving       string
	TaildropReceived        string
	TaildropSendCanceled    string
	VPNConnecting           string
	VPNAuthentication       string
	VPNConnected            string
	VPNSuspended            string
	VPNError                string
	VPNUsername             string
	VPNPassword             string
	VPNResponse             string
	VPNDeviceCodeMessage    string
	VPNLocalLoginMessage    string
	Unknown                 string
}

var defaultLocale = &Locale{
	Locale:                  "en",
	DeprecatedMessage:       "%s is deprecated in sing-box %s and will be removed in sing-box %s. Please check the documentation for migration.",
	DeprecatedMessageNoLink: "%s is deprecated in sing-box %s and will be removed in sing-box %s.",
	InsecureFeatureMessage:  "%s is considered insecure in the graphical client for sing-box on %s. Enable Insecure Mode in `Settings - Core - Insecure Mode` to use it.",
	ExternalPathFeature:     "Access to %s (outside of the working directory) is considered insecure in the graphical client for sing-box on %s. Enable Insecure Mode in `Settings - Core - Insecure Mode` to use it.",
	TailscaleInitializing:   "Initializing",
	TailscaleInUse:          "In use by another user",
	TailscaleNeedsLogin:     "Needs login",
	TailscaleNeedsApproval:  "Needs approval",
	TailscaleStopped:        "Stopped",
	TailscaleStarting:       "Starting",
	TailscaleRunning:        "Running",
	TaildropReceiving:       "Receiving %s from %s",
	TaildropReceived:        "%s received from %s",
	TaildropSendCanceled:    "Sending %s canceled by receiver",
	VPNConnecting:           "Connecting",
	VPNAuthentication:       "Authentication required",
	VPNConnected:            "Connected",
	VPNSuspended:            "Suspended",
	VPNError:                "Error",
	VPNUsername:             "Username",
	VPNPassword:             "Password",
	VPNResponse:             "Response",
	VPNDeviceCodeMessage:    "Enter code %s on the login page.",
	VPNLocalLoginMessage:    "Open the login page on the device running sing-box.",
	Unknown:                 "Unknown",
}

type contextKey struct{}

func init() {
	current.Store(defaultLocale)
}

func Current() *Locale {
	return current.Load()
}

func ContextWithLocale(ctx context.Context, localeID string) (context.Context, bool) {
	selectedLocale, loaded := selectLocale(localeID)
	if !loaded {
		return ctx, false
	}
	return context.WithValue(ctx, contextKey{}, selectedLocale), true
}

func FromContext(ctx context.Context) *Locale {
	selectedLocale, loaded := ctx.Value(contextKey{}).(*Locale)
	if loaded {
		return selectedLocale
	}
	return Current()
}

func Set(localeID string) bool {
	selectedLocale, loaded := selectLocale(localeID)
	if !loaded {
		return false
	}
	current.Store(selectedLocale)
	return true
}

func selectLocale(localeID string) (*Locale, bool) {
	localeEntries := strings.Split(localeID, ",")
	for i, localeEntry := range localeEntries {
		languageID, options, hasOptions := strings.Cut(localeEntry, ";")
		languageID, _, _ = strings.Cut(strings.TrimSpace(languageID), "@")
		languageID = strings.ReplaceAll(languageID, "_", "-")
		if !hasOptions {
			languageID, _, _ = strings.Cut(languageID, ".")
		}
		switch {
		case strings.EqualFold(languageID, "C"), strings.EqualFold(languageID, "POSIX"):
			languageID = "en"
		case strings.EqualFold(languageID, "zh-CHS"):
			languageID = "zh-Hans"
		case strings.EqualFold(languageID, "zh-CHT"):
			languageID = "zh-Hant"
		}
		localeEntries[i] = languageID
		if hasOptions {
			localeEntries[i] += ";" + options
		}
	}
	localeID = strings.Join(localeEntries, ",")
	tags, _, err := language.ParseAcceptLanguage(localeID)
	if err != nil || len(tags) == 0 {
		return nil, false
	}
	for i, tag := range tags {
		base, script, _ := tag.Raw()
		if base.String() != "yue" {
			continue
		}
		if script.String() == "Hans" {
			tags[i] = language.SimplifiedChinese
		} else {
			tags[i] = language.MustParse("zh-HK")
		}
	}
	_, localeIndex, confidence := localeMatcher.Match(tags...)
	if confidence == language.No {
		return defaultLocale, true
	}
	return locales[localeIndex], true
}

func (l *Locale) TailscaleStateText(state string) string {
	switch state {
	case "NoState":
		return l.TailscaleInitializing
	case "InUseOtherUser":
		return l.TailscaleInUse
	case "NeedsLogin":
		return l.TailscaleNeedsLogin
	case "NeedsMachineAuth":
		return l.TailscaleNeedsApproval
	case "Stopped":
		return l.TailscaleStopped
	case "Starting":
		return l.TailscaleStarting
	case "Running":
		return l.TailscaleRunning
	default:
		return l.Unknown
	}
}

func (l *Locale) VPNStateText(state string) string {
	switch state {
	case "connecting":
		return l.VPNConnecting
	case "auth-pending":
		return l.VPNAuthentication
	case "connected":
		return l.VPNConnected
	case "suspended":
		return l.VPNSuspended
	case "error":
		return l.VPNError
	default:
		return l.Unknown
	}
}

func (l *Locale) VPNFieldLabel(name string) string {
	switch name {
	case C.VPNFieldUsername:
		return l.VPNUsername
	case C.VPNFieldPassword:
		return l.VPNPassword
	case C.VPNFieldSecret:
		return l.VPNResponse
	default:
		return name
	}
}
