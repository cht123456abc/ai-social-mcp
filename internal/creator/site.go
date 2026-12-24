// Package creator manages the common creator-center workflow. Sites own their DOM contracts.
package creator

import (
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/publication"
	"github.com/go-rod/rod"
)

type Site struct {
	WatchReceipt                                                 func(*rod.Page, publication.Post, time.Time) func() (string, time.Time)
	Platform, Origin, Home, List, Upload                         string
	ProfileSelector, HandlePattern, QRSelector, QRText           string
	QRSwitchSelector, UploadEntryButton                          string
	Read, Editor, Button, EditPath, Verification                 string
	EditQuery, ShadowHost, ReplacementUpload                     string
	PrivateCardReceipt                                           bool
	Private                                                      bool
	Frame                                                        bool
	LoginGrace                                                   time.Duration
	fillTimeout, configureTimeout, submitTimeout, receiptTimeout time.Duration
	receiptInterval, pollInterval                                time.Duration
}

func durationOr(v, fallback time.Duration) time.Duration {
	if v > 0 {
		return v
	}
	return fallback
}

func (d Site) fillWindow() time.Duration { return durationOr(d.fillTimeout, 20*time.Second) }
func (d Site) configureWindow() time.Duration {
	return durationOr(d.configureTimeout, 75*time.Second)
}
func (d Site) submitWindow() time.Duration  { return durationOr(d.submitTimeout, 25*time.Second) }
func (d Site) receiptWindow() time.Duration { return durationOr(d.receiptTimeout, 60*time.Second) }
func (d Site) receiptStep() time.Duration   { return durationOr(d.receiptInterval, 2*time.Second) }
func (d Site) pollStep() time.Duration      { return durationOr(d.pollInterval, 500*time.Millisecond) }
