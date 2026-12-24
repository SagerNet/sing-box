package ssmapi

import (
	"slices"
	"sync"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
)

type UserManager struct {
	access         sync.Mutex
	userNames      []string
	usersMap       map[string]string
	server         adapter.ManagedSSMServer
	trafficManager *TrafficManager
}

func NewUserManager(inbound adapter.ManagedSSMServer, trafficManager *TrafficManager) *UserManager {
	return &UserManager{
		usersMap:       make(map[string]string),
		server:         inbound,
		trafficManager: trafficManager,
	}
}

func (m *UserManager) postUpdate(updated bool) error {
	uPSKs := common.Map(m.userNames, func(username string) string {
		return m.usersMap[username]
	})
	err := m.server.UpdateUsers(slices.Clone(m.userNames), uPSKs)
	if err != nil {
		return err
	}
	if updated {
		m.trafficManager.UpdateUsers(m.userNames)
	}
	return nil
}

func (m *UserManager) List() []*UserObject {
	m.access.Lock()
	defer m.access.Unlock()
	return common.Map(m.userNames, func(username string) *UserObject {
		return &UserObject{
			UserName: username,
			Password: m.usersMap[username],
		}
	})
}

func (m *UserManager) Add(username string, password string) error {
	m.access.Lock()
	defer m.access.Unlock()
	if _, found := m.usersMap[username]; found {
		return E.New("user ", username, " already exists")
	}
	m.userNames = append(m.userNames, username)
	m.usersMap[username] = password
	return m.postUpdate(true)
}

func (m *UserManager) Get(username string) (string, bool) {
	m.access.Lock()
	defer m.access.Unlock()
	if password, found := m.usersMap[username]; found {
		return password, true
	}
	return "", false
}

func (m *UserManager) Update(username string, password string) error {
	m.access.Lock()
	defer m.access.Unlock()
	if _, found := m.usersMap[username]; !found {
		m.userNames = append(m.userNames, username)
	}
	m.usersMap[username] = password
	return m.postUpdate(true)
}

func (m *UserManager) Delete(username string) error {
	m.access.Lock()
	defer m.access.Unlock()
	index := slices.Index(m.userNames, username)
	if index != -1 {
		m.userNames = slices.Delete(m.userNames, index, index+1)
	}
	delete(m.usersMap, username)
	return m.postUpdate(true)
}
