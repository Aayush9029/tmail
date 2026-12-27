package cmd

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"os/exec"
	"runtime"

	"github.com/Aayush9029/tmail/internal/api"
	"github.com/Aayush9029/tmail/internal/config"
	"github.com/Aayush9029/tmail/internal/ui"
)

const (
	addrLen = 8
	passLen = 12
	charset = "abcdefghijklmnopqrstuvwxyz0123456789"
)

func randomString(length int, chars string) string {
	b := make([]byte, length)
	for i := range b {
		n, _ := rand.Int(rand.Reader, big.NewInt(int64(len(chars))))
		b[i] = chars[n.Int64()]
	}
	return string(b)
}

func copyToClipboard(text string) bool {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("pbcopy")
	case "linux":
		cmd = exec.Command("xclip", "-selection", "clipboard")
	default:
		return false
	}
	cmd.Stdin = nil
	pipe, err := cmd.StdinPipe()
	if err != nil {
		return false
	}
	if err := cmd.Start(); err != nil {
		return false
	}
	pipe.Write([]byte(text))
	pipe.Close()
	return cmd.Wait() == nil
}

func Generate() {
	ui.Header("tmail")

	// Check if account already exists
	if existing, _ := config.Load(); existing != nil {
		ui.Error(fmt.Sprintf("account already exists: %s", existing.Address))
		ui.Status("run 'tmail delete' first to remove it")
		return
	}

	client := api.New()

	ui.Waiting("fetching domains...")
	domain, err := activeDomain(client)

	var acct *config.Account
	if err == nil {
		ui.Waiting("creating account...")
		acct, err = createMailTM(client, domain)
	} else {
		ui.Status(fmt.Sprintf("mail.tm unavailable (%v), using GrabMail", err))
		ui.Waiting("creating address...")
		acct, err = createGrabMail(api.NewGrabMail(randomString(inboxLen, charset)))
	}
	if err != nil {
		ui.Fatalf("%v", err)
	}

	if err := config.Save(acct); err != nil {
		ui.Fatalf("failed to save config: %v", err)
	}

	fmt.Println()
	ui.Success(fmt.Sprintf("created %s%s%s", ui.Cyan, acct.Address, ui.Reset))

	if copyToClipboard(acct.Address) {
		ui.Status("copied to clipboard")
	}
	fmt.Println()
}
