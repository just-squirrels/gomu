package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sort"
	"strconv"
	"strings"
)

type Character struct {
	Name     string `json:"name"`
	Password string `json:"password"`
}

type World struct {
	Name       string      `json:"name"`
	Host       string      `json:"host"`
	SSL        bool        `json:"ssl"`
	Character  Character   `json:"character"`
	Characters []Character `json:"characters"`
	AutoLogin  bool        `json:"auto_login"`
}

func (w World) Address() string {
	return w.Host
}

func (w World) DisplayName() string {
	if w.Name != "" {
		return w.Name
	}
	return w.Address()
}

func (w World) NeedsCharacter() bool {
	return w.AutoLogin && w.Character.Name == "" && len(w.Characters) > 1
}

type Options struct {
	ConfigPath string
	Selector   string
	DirectSet  bool
	Host       string
	WorldName  string
	SSL        bool
	Character  string
	Password   string
	AutoLogin  bool
}

type fileWorld struct {
	Name       string      `json:"name"`
	Host       string      `json:"host"`
	SSL        bool        `json:"ssl"`
	Character  *Character  `json:"character"`
	Characters []Character `json:"characters"`
	AutoLogin  *bool       `json:"auto_login"`
}

type fileConfig struct {
	Worlds     []fileWorld `json:"worlds"`
	World      *fileWorld  `json:"world"`
	Name       string      `json:"name"`
	Host       string      `json:"host"`
	SSL        bool        `json:"ssl"`
	Character  Character   `json:"character"`
	Characters []Character `json:"characters"`
	AutoLogin  *bool       `json:"auto_login"`
}

func Resolve(opts Options) ([]World, *World, error) {
	if opts.ConfigPath != "" {
		if opts.DirectSet {
			return nil, nil, errors.New("--config cannot be combined with individual connection flags")
		}
		worlds, err := loadFile(opts.ConfigPath)
		if err != nil {
			return nil, nil, err
		}
		selected, err := selectWorld(worlds, opts.Selector)
		if err != nil {
			return nil, nil, err
		}
		selected, err = selectCharacter(worlds, selected, opts.Character)
		return worlds, selected, err
	}

	if opts.Selector != "" {
		return nil, nil, errors.New("--world requires --config")
	}
	if opts.Host == "" {
		if opts.DirectSet {
			return nil, nil, errors.New("--host is required when using individual connection flags")
		}
		return nil, nil, nil
	}

	host, err := NormalizeHost(opts.Host)
	if err != nil {
		return nil, nil, err
	}
	world := World{
		Name:      strings.TrimSpace(opts.WorldName),
		Host:      host,
		SSL:       opts.SSL,
		AutoLogin: opts.AutoLogin,
		Character: Character{Name: strings.TrimSpace(opts.Character), Password: opts.Password},
	}
	if world.Character.Name != "" || world.Character.Password != "" {
		world.Characters = []Character{world.Character}
	}
	if err := validateWorld(world); err != nil {
		return nil, nil, err
	}
	return []World{world}, &world, nil
}

func loadFile(path string) ([]World, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var raw fileConfig
	if err := decoder.Decode(&raw); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}
	var extra json.RawMessage
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, fmt.Errorf("parse config %s: multiple JSON values", path)
		}
		return nil, fmt.Errorf("parse config %s: trailing data: %w", path, err)
	}

	if raw.World != nil && len(raw.Worlds) > 0 {
		return nil, errors.New("config cannot contain both world and worlds")
	}
	if (raw.Character.Name != "" || raw.Character.Password != "") && raw.Characters != nil {
		return nil, errors.New("top-level character and characters cannot be combined")
	}
	if (raw.World != nil || len(raw.Worlds) > 0) && (raw.Name != "" || raw.Host != "" || raw.SSL) {
		return nil, errors.New("top-level connection fields cannot be combined with world or worlds")
	}

	var entries []fileWorld
	switch {
	case raw.World != nil:
		entries = []fileWorld{*raw.World}
	case len(raw.Worlds) > 0:
		entries = raw.Worlds
	default:
		entry := fileWorld{
			Name: raw.Name, Host: raw.Host, SSL: raw.SSL,
			Characters: raw.Characters, AutoLogin: raw.AutoLogin,
		}
		if raw.Character.Name != "" || raw.Character.Password != "" {
			entry.Character = &raw.Character
		}
		entries = []fileWorld{entry}
	}

	worlds := make([]World, 0, len(entries))
	seen := make(map[string]struct{})
	for i, entry := range entries {
		if entry.Character != nil && entry.Characters != nil {
			return nil, fmt.Errorf("world %d: character and characters cannot be combined", i+1)
		}
		characters := raw.Characters
		if raw.Character.Name != "" || raw.Character.Password != "" {
			characters = []Character{raw.Character}
		}
		if entry.Character != nil {
			characters = []Character{*entry.Character}
		} else if entry.Characters != nil {
			characters = entry.Characters
		}
		for index := range characters {
			characters[index].Name = strings.TrimSpace(characters[index].Name)
		}
		autoLogin := false
		if raw.AutoLogin != nil {
			autoLogin = *raw.AutoLogin
		}
		if entry.AutoLogin != nil {
			autoLogin = *entry.AutoLogin
		}
		host, err := NormalizeHost(entry.Host)
		if err != nil {
			return nil, fmt.Errorf("world %d: %w", i+1, err)
		}
		world := World{
			Name: strings.TrimSpace(entry.Name), Host: host,
			SSL: entry.SSL, Characters: characters, AutoLogin: autoLogin,
		}
		if len(world.Characters) == 1 {
			world.Character = world.Characters[0]
		}
		if err := validateWorld(world); err != nil {
			return nil, fmt.Errorf("world %d: %w", i+1, err)
		}
		key := strings.ToLower(world.DisplayName())
		if _, exists := seen[key]; exists {
			return nil, fmt.Errorf("duplicate world name %q", world.DisplayName())
		}
		seen[key] = struct{}{}
		worlds = append(worlds, world)
	}
	if len(worlds) == 0 {
		return nil, errors.New("config does not define a world")
	}
	return worlds, nil
}

func NormalizeHost(host string) (string, error) {
	host = strings.TrimSpace(host)
	if host == "" {
		return "", errors.New("host is required")
	}
	domain, portText, err := net.SplitHostPort(host)
	if err != nil {
		return "", fmt.Errorf("invalid host %q: expected domain:port", host)
	}
	if domain == "" {
		return "", errors.New("host domain is required")
	}
	if strings.ContainsAny(domain, "\r\n\x00") {
		return "", errors.New("host domain contains invalid characters")
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return "", fmt.Errorf("host port must be between 1 and 65535 (got %q)", portText)
	}
	return net.JoinHostPort(domain, strconv.Itoa(port)), nil
}

func validateWorld(world World) error {
	if _, err := NormalizeHost(world.Host); err != nil {
		return err
	}
	seen := make(map[string]struct{})
	for index, character := range world.Characters {
		if character.Name == "" {
			return fmt.Errorf("character %d: name is required", index+1)
		}
		key := strings.ToLower(character.Name)
		if _, exists := seen[key]; exists {
			return fmt.Errorf("duplicate character name %q", character.Name)
		}
		seen[key] = struct{}{}
	}
	if world.AutoLogin && len(world.Characters) == 0 {
		return fmt.Errorf("world %s: auto_login requires at least one character", world.DisplayName())
	}
	if world.AutoLogin {
		for _, character := range world.Characters {
			if character.Password == "" {
				return fmt.Errorf("world %s: auto_login requires a password for character %s", world.DisplayName(), character.Name)
			}
		}
	}
	return nil
}

func selectWorld(worlds []World, selector string) (*World, error) {
	if selector == "" {
		if len(worlds) == 1 {
			world := worlds[0]
			return &world, nil
		}
		return nil, nil
	}
	for _, world := range worlds {
		if strings.EqualFold(world.DisplayName(), selector) {
			selected := world
			return &selected, nil
		}
	}
	names := make([]string, 0, len(worlds))
	for _, world := range worlds {
		names = append(names, world.DisplayName())
	}
	sort.Strings(names)
	return nil, fmt.Errorf("world %q not found (available: %s)", selector, strings.Join(names, ", "))
}

func selectCharacter(worlds []World, selected *World, selector string) (*World, error) {
	selector = strings.TrimSpace(selector)
	if selected == nil {
		if selector != "" {
			return nil, errors.New("--character requires --world when the config contains multiple worlds")
		}
		return nil, nil
	}
	if selector == "" {
		return selected, nil
	}
	for _, character := range selected.Characters {
		if strings.EqualFold(character.Name, selector) {
			selected.Character = character
			if err := validateWorld(*selected); err != nil {
				return nil, err
			}
			for index := range worlds {
				if strings.EqualFold(worlds[index].DisplayName(), selected.DisplayName()) {
					worlds[index].Character = character
				}
			}
			return selected, nil
		}
	}
	if len(selected.Characters) == 0 {
		return nil, fmt.Errorf("world %q has no configured characters", selected.DisplayName())
	}
	names := make([]string, 0, len(selected.Characters))
	for _, character := range selected.Characters {
		names = append(names, character.Name)
	}
	sort.Strings(names)
	return nil, fmt.Errorf("character %q not found in world %s (available: %s)", selector, selected.DisplayName(), strings.Join(names, ", "))
}
