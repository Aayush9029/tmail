package cmd

import (
	"errors"
	"fmt"

	"github.com/Aayush9029/tmail/internal/api"
	"github.com/Aayush9029/tmail/internal/config"
)

const inboxLen = 16

type mailbox interface {
	Account() (*api.AccountInfo, error)
	ListMessages() ([]api.MessageSummary, error)
	GetMessage(id string) (*api.MessageFull, error)
	Delete() error
}

type mailTM struct {
	*api.Client
	id string
}

func (m mailTM) Account() (*api.AccountInfo, error) { return m.GetAccount(m.id) }
func (m mailTM) Delete() error                      { return m.DeleteAccount(m.id) }

func openMailbox(acct *config.Account) mailbox {
	if acct.Provider == config.GrabMail {
		return api.NewGrabMailAt(api.GrabMailURL, acct.ID)
	}
	return mailTM{api.NewWithToken(acct.Token), acct.ID}
}

var errNoDomains = errors.New("no active domains available")

func activeDomain(client *api.Client) (string, error) {
	domains, err := client.ListDomains()
	if err != nil {
		return "", err
	}
	for _, d := range domains {
		if d.IsActive {
			return d.Domain, nil
		}
	}
	return "", errNoDomains
}

func createMailTM(client *api.Client, domain string) (*config.Account, error) {
	address := randomString(addrLen, charset) + "@" + domain
	password := randomString(passLen, charset+"ABCDEFGHIJKLMNOPQRSTUVWXYZ!@#$%")

	acct, err := client.CreateAccount(address, password)
	if err != nil {
		return nil, fmt.Errorf("failed to create account: %w", err)
	}
	token, _, err := client.GetToken(address, password)
	if err != nil {
		return nil, fmt.Errorf("failed to get token: %w", err)
	}
	return &config.Account{ID: acct.ID, Address: address, Password: password, Token: token}, nil
}

func createGrabMail(client *api.GrabMail) (*config.Account, error) {
	info, err := client.Account()
	if err != nil {
		return nil, fmt.Errorf("failed to create GrabMail address: %w", err)
	}
	return &config.Account{Provider: config.GrabMail, ID: info.ID, Address: info.Address}, nil
}
