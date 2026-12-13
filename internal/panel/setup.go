package panel

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"strings"
	"time"

	"github.com/Umupa/Kami/internal/config"
	"github.com/Umupa/Kami/internal/llm"
	"github.com/Umupa/Kami/internal/operator"
)

type Connection struct {
	Model *config.Model
	Known bool
	Reply string
	Took  time.Duration
	Err   error
}

type setupTab int

const (
	apiTab setupTab = iota
	localTab
	subscriptionTab
	agentTab
	permissionsTab
	sampleTab
	successTab
)

type setupPage struct {
	path                                             string
	awaiting                                         bool
	tab, back                                        setupTab
	original                                         []byte
	savedEndpoint                                    string
	provider                                         int
	draft                                            config.Model
	base, details, expanded, copied, legacy, confirm bool
	choices                                          []llm.Choice
	status, problem                                  string
	perms                                            []operator.Permission
	cancel                                           context.CancelFunc
	serial                                           int
	saving, focus                                    bool
	oldHeight                                        int
}

func (p *Panel) unconfigured() bool { return p.cfg != nil && p.cfg.Model == nil && !p.deps.Demo }
func (p *Panel) agentPrompt() string {
	if p.deps.AgentPrompt != nil {
		return p.deps.AgentPrompt()
	}
	return ""
}
func (p *Panel) greet() {
	if p.setup == nil && p.unconfigured() && !p.setupDismissed && !p.noteMode() {
		p.OpenModel()
	}
}

func (p *Panel) OpenModel() {
	if p.setup != nil && p.setup.saving {
		return
	}
	p.closeSetup()
	s := &setupPage{path: p.deps.Store.Path(), original: p.deps.Store.Original(), oldHeight: p.height, focus: true}
	p.setup = s
	s.preset(0)
	if m := p.cfg.Model; m != nil {
		s.loadModel(m)
	}
	p.refreshPermissions()
}

// Editing the address drops the entire saved URL, including any query
// credentials. A test of an unchanged service keeps those parameters.
func (s *setupPage) loadModel(m *config.Model) {
	s.provider = len(config.Providers) - 1
	for i, pr := range config.Providers {
		if m.Endpoint == pr.Model.Endpoint {
			s.provider = i
			break
		}
	}
	s.savedEndpoint = m.Endpoint
	s.draft = config.Model{Endpoint: llm.SafeEndpoint(m.Endpoint), Auth: m.Auth, Format: m.Format, Model: m.Model}
	s.base = false
	s.details = s.provider == len(config.Providers)-1
}

func (s *setupPage) endpoint() string {
	if s.savedEndpoint != "" && !s.base && s.draft.Endpoint == llm.SafeEndpoint(s.savedEndpoint) {
		return s.savedEndpoint
	}
	return config.Endpoint(s.draft.Endpoint, s.draft.Format, s.base)
}

func (p *Panel) OpenPermissions() {
	if p.setup == nil {
		p.OpenModel()
	}
	p.selectTab(permissionsTab)
}
func (p *Panel) refreshPermissions() {
	if p.setup != nil && p.deps.Permissions != nil {
		p.setup.perms = p.deps.Permissions()
	}
}
func (p *Panel) closeSetup() {
	s := p.setup
	if s == nil || s.saving {
		return
	}
	s.invalidate()
	s.draft.APIKey = ""
	s.original = nil
	p.setup = nil
	p.heldOpen = false
	p.applyLevel()
	if !p.setupDismissed && p.deps.OnDismiss != nil {
		p.deps.OnDismiss()
	}
	p.setupDismissed = true
	if s.oldHeight > 0 {
		p.resizeTo(s.oldHeight)
	}
	if p.noteMode() {
		p.notes.focusNote = true
	} else if p.operatorSession() {
		p.followIn.Focus()
	} else {
		p.sourceIn.Focus()
	}
}

func (s *setupPage) invalidate() {
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	s.serial++
	s.status, s.problem = "", ""
	s.confirm, s.legacy = false, false
}

func (s *setupPage) preset(i int) {
	s.invalidate()
	s.choices = nil
	s.provider = i
	s.savedEndpoint = ""
	s.draft = config.Providers[i].Model
	s.base = i == len(config.Providers)-1
	s.details = s.base
	s.focus = true
}
func (p *Panel) selectTab(tab setupTab) {
	s := p.setup
	if s == nil || s.saving {
		return
	}
	if s.tab < permissionsTab {
		s.back = s.tab
	}
	s.invalidate()
	s.tab = tab
	s.awaiting = false
	s.copied = false
	s.expanded = false
	s.choices = nil
	s.focus = true
	s.draft.APIKey = ""
	if tab == apiTab {
		s.preset(0)
	}
	if tab == permissionsTab {
		p.refreshPermissions()
	}
	if tab == localTab || tab == subscriptionTab {
		s.preset(len(config.Providers) - 1)
		s.draft.Auth = config.AuthNone
		s.details = false
		if tab == localTab {
			p.discover()
		}
	}
}
func (s *setupPage) begin(status string) (context.Context, int) {
	s.invalidate()
	s.status = status
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	s.cancel = cancel
	return ctx, s.serial
}

func (p *Panel) discover() {
	s := p.setup
	if s == nil || s.saving {
		return
	}
	gateway, remote := s.tab == subscriptionTab, s.tab == apiTab
	provider := config.Providers[s.provider]
	if remote && provider.Models == "" {
		return
	}
	key := s.draft.APIKey
	if remote {
		if s.draft.Endpoint != provider.Model.Endpoint {
			s.problem = "请先恢复服务商地址，再获取模型列表"
			return
		}
		if key == "" && p.cfg.Model != nil && p.cfg.Model.Endpoint == s.draft.Endpoint {
			key = p.cfg.Model.APIKey
		}
		if strings.TrimSpace(key) == "" && provider.Name != "OpenRouter" {
			s.problem = "请先填写 API Key"
			return
		}
	}
	discover := p.deps.Discover
	if discover == nil {
		discover = llm.Discover
	}
	ctx, seq := s.begin("正在查找可用模型…")
	s.choices = nil
	p.background(func() {
		var choices []llm.Choice
		var err error
		if remote {
			var ids []string
			ids, err = llm.Models(ctx, provider.Models, provider.Model.Auth, key)
			for _, id := range ids {
				choices = append(choices, llm.Choice{ID: id, Source: provider.Name, Endpoint: provider.Model.Endpoint})
			}
		} else {
			choices, err = discover(ctx, gateway)
		}
		p.post(func() {
			if p.setup != s || seq != s.serial {
				return
			}
			s.invalidate()
			switch {
			case err != nil:
				s.problem = connectionProblem(err)
			case len(choices) == 0:
				s.problem = "没有找到可用模型，请先加载模型或手动填写"
			default:
				s.choices = choices
				if len(choices) == 1 {
					s.choose(choices[0])
				}
			}
		})
	})
}
func (s *setupPage) choose(choice llm.Choice) {
	s.invalidate()
	s.draft.Model = choice.ID
	if s.tab != apiTab {
		s.draft.Endpoint = choice.Endpoint
		s.base = false
		s.draft.Auth = config.AuthNone
		s.draft.APIKey = ""
	}
}
func (s *setupPage) candidate(current *config.Model) config.Model {
	m := s.draft
	m.Endpoint = s.endpoint()
	if current != nil && current.Endpoint == m.Endpoint && current.Auth == m.Auth && current.Format == m.Format {
		if m.APIKey == "" {
			m.APIKey = current.APIKey
		}
		m.Headers, m.Body, m.ContextWindow = current.Headers, current.Body, current.ContextWindow
	}
	if m.Auth == config.AuthNone {
		m.APIKey = ""
	}
	return m
}

func (p *Panel) testModel() {
	s := p.setup
	if s == nil || s.saving || s.cancel != nil {
		return
	}
	m := s.candidate(p.cfg.Model)
	store := p.deps.Store
	out, model, err := store.WithModel(s.original, m, s.legacy)
	if err != nil {
		s.legacy = errors.Is(err, config.ErrLegacy)
		s.problem = err.Error()
		return
	}
	if u, e := url.Parse(model.Endpoint); e == nil && u.Scheme == "http" && u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost" && u.Hostname() != "::1" && !s.confirm {
		s.problem = "远程 HTTP 会明文发送密钥和内容，请改用 HTTPS，或再次确认"
		s.confirm = true
		return
	}
	ctx, seq := s.begin("正在测试连接…")
	client := p.deps.Client(*model)
	p.background(func() {
		reply, took, err := llm.Ping(ctx, client, *model, model.APIKey)
		p.post(func() {
			if p.setup != s || seq != s.serial {
				return
			}
			s.invalidate()
			result := Connection{Model: model, Known: true, Reply: llm.Redact(reply, *model), Took: took, Err: err}
			if err != nil {
				s.problem = connectionProblem(err)
				if reflect.DeepEqual(p.cfg.Model, model) && p.deps.Tested != nil {
					p.deps.Tested(result)
				}
				return
			}
			s.saving = true
			s.status = "正在保存…"
			if p.deps.Tested != nil {
				p.deps.Tested(result)
			}
			before := s.original
			p.background(func() {
				err := store.Replace(before, out)
				p.post(func() {
					s.saving = false
					s.status = ""
					snap := store.Snapshot()
					if err != nil || snap.Err != nil || !reflect.DeepEqual(snap.Config.Model, model) {
						if p.deps.Tested != nil {
							p.deps.Tested(Connection{})
						}
						s.problem = "测试通过，未保存。请重新打开设置并检查文件是否被修改或只读"
						return
					}
					if p.cfg != snap.Config {
						p.applyConfig(snap.Config)
					}
					s.original = store.Original()
					p.SetConnection(result)
					s.tab = successTab
					s.status = ""
					s.awaiting = false
					s.draft.APIKey = ""
					s.focus = true
					p.refreshPermissions()
				})
			})
		})
	})
}
func (p *Panel) SetConnection(c Connection) {
	p.connection = c
	if s := p.setup; s != nil {
		if s.tab == successTab && (c.Model == nil || !c.Known || c.Err != nil || !reflect.DeepEqual(c.Model, p.cfg.Model)) {
			s.tab = apiTab
		}
		if s.awaiting && c.Known && reflect.DeepEqual(c.Model, p.cfg.Model) {
			s.status = ""
			if c.Err == nil && c.Model != nil {
				s.tab = successTab
				s.awaiting = false
				p.refreshPermissions()
			}
		}
	}
	if p.win != nil {
		p.win.Invalidate()
	}
}
func connectionProblem(err error) string {
	title, next := failureText(err)
	var le *llm.Error
	if errors.As(err, &le) && le.Status != 0 {
		title = fmt.Sprintf("HTTP %d · %s", le.Status, title)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "连接超时，请检查服务与代理"
	}
	if next == "⌘C 复制提示词" {
		return title + " 请检查地址、模型和密钥"
	}
	return title + strings.TrimSuffix(strings.TrimSuffix(next, " ⏎"), "重试")
}

func (p *Panel) configErr() error {
	if p.deps.Store == nil {
		return nil
	}
	return p.deps.Store.Snapshot().Err
}
func fixable(err error) bool {
	var le *llm.Error
	return errors.As(err, &le) && le.Kind == llm.KindConfig && le != errNoModel
}
