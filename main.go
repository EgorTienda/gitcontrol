package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	defaultGitServer = "https://github.com"
	defaultGHBin     = "auto"
)

type Config struct {
	GHBin     string
	GitServer string
}

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	cmd := os.Args[1]
	args := os.Args[2:]

	var err error
	switch cmd {
	case "init":
		err = cmdInit(args)
	case "config":
		err = cmdConfig(args)
	case "clone":
		err = cmdClone(args)
	case "clone-and-switch-branch":
		err = cmdCloneAndSwitchBranch(args)
	case "change-branch":
		err = cmdChangeBranch(args)
	case "push":
		err = cmdPush(args)
	case "merge":
		err = cmdMerge(args)
	case "pull":
		err = cmdPull(args)
	case "fetch":
		err = cmdFetch(args)
	default:
		fmt.Fprintf(os.Stderr, "Неизвестная команда: %s\n\n", cmd)
		printUsage()
		os.Exit(1)
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "Ошибка: %v\n", err)
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println(`gitcontrol — обёртка над основными командами Git

Использование:
  gitcontrol init <name_repo> [directory] [orgname]  Инициализировать репозиторий и опубликовать на GitHub (private)
  gitcontrol config edit                                Открыть %USERPROFILE%\.gitcontrol\config.yml в notepad
  gitcontrol config set <key> <value>                  Задать параметр (gh.bin, git.server)
  gitcontrol clone <url> [dir]                         Клонировать репозиторий
  gitcontrol clone-and-switch-branch <url> <branch>    Клонировать и переключиться на ветку
  gitcontrol change-branch <branch>                    Переключиться на ветку
  gitcontrol push <branch>                             Запушить ветку в origin
  gitcontrol merge <branch>                            Слить изменения текущей ветки в <branch>
  gitcontrol pull                                      Получить и влить изменения (git pull)
  gitcontrol fetch                                     Получить данные с удалённого репозитория (git fetch)`)
}

// --- Работа с конфигурацией ---

func configFilePath() (string, error) {
	home := os.Getenv("USERPROFILE")
	if home == "" {
		var err error
		home, err = os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("не удалось определить домашний каталог: %w", err)
		}
	}
	return filepath.Join(home, ".gitcontrol", "config.yml"), nil
}

func defaultConfig() Config {
	return Config{
		GHBin:     defaultGHBin,
		GitServer: defaultGitServer,
	}
}

func writeConfig(path string, cfg Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("не удалось создать каталог конфигурации: %w", err)
	}

	if cfg.GHBin == "" {
		cfg.GHBin = defaultGHBin
	}
	if cfg.GitServer == "" {
		cfg.GitServer = defaultGitServer
	}

	content := fmt.Sprintf(`gh:
  bin: %q
git:
  server: %q
`, cfg.GHBin, cfg.GitServer)

	return os.WriteFile(path, []byte(content), 0o644)
}

func loadConfig() (Config, string, error) {
	path, err := configFilePath()
	if err != nil {
		return Config{}, "", err
	}

	cfg := defaultConfig()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			if writeErr := writeConfig(path, cfg); writeErr != nil {
				return Config{}, path, writeErr
			}
			return cfg, path, nil
		}
		return Config{}, path, err
	}

	var section string
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		if strings.HasPrefix(line, "gh.bin:") {
			cfg.GHBin = unquoteYAML(strings.TrimSpace(strings.TrimPrefix(line, "gh.bin:")))
			continue
		}
		if strings.HasPrefix(line, "git.server:") {
			cfg.GitServer = unquoteYAML(strings.TrimSpace(strings.TrimPrefix(line, "git.server:")))
			continue
		}

		if strings.HasSuffix(line, ":") {
			section = strings.TrimSuffix(line, ":")
			continue
		}

		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		val := unquoteYAML(strings.TrimSpace(parts[1]))

		switch section {
		case "gh":
			if key == "bin" && val != "" {
				cfg.GHBin = val
			}
		case "git":
			if key == "server" && val != "" {
				cfg.GitServer = val
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return Config{}, path, err
	}

	return cfg, path, nil
}

func unquoteYAML(s string) string {
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		return s[1 : len(s)-1]
	}
	if idx := strings.Index(s, " #"); idx != -1 {
		s = strings.TrimSpace(s[:idx])
	}
	return s
}

func cmdConfig(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("использование: config edit | config set <key> <value>")
	}

	switch args[0] {
	case "edit":
		cfg, path, err := loadConfig()
		if err != nil {
			return err
		}
		if err := writeConfig(path, cfg); err != nil {
			return err
		}
		cmd := exec.Command("notepad", path)
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("не удалось запустить notepad для %s: %w", path, err)
		}
		fmt.Printf("Открыт файл конфигурации: %s\n", path)
		return nil

	case "set":
		if len(args) < 3 {
			return fmt.Errorf("использование: config set <key> <value> (ключи: gh.bin, git.server)")
		}
		key := args[1]
		value := strings.Join(args[2:], " ")

		cfg, path, err := loadConfig()
		if err != nil {
			return err
		}

		switch key {
		case "gh.bin":
			cfg.GHBin = value
		case "git.server":
			cfg.GitServer = strings.TrimRight(value, "/")
		default:
			return fmt.Errorf("неизвестный параметр '%s'. Доступные параметры: gh.bin, git.server", key)
		}

		if err := writeConfig(path, cfg); err != nil {
			return err
		}
		fmt.Printf("Параметр '%s' сохранён в %s\n", key, path)
		return nil

	default:
		return fmt.Errorf("неизвестная подкоманда config '%s'. Используйте: edit или set", args[0])
	}
}

func resolveGHBinary(ghBin string) (string, error) {
	if ghBin != "" && ghBin != "auto" {
		if _, err := os.Stat(ghBin); err != nil {
			return "", fmt.Errorf("указанный gh.bin не найден (%s): %w", ghBin, err)
		}
		return ghBin, nil
	}

	if p, err := exec.LookPath("gh"); err == nil {
		return p, nil
	}

	candidates := []string{
		filepath.Join(os.Getenv("ProgramFiles"), "GitHub CLI", "gh.exe"),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "GitHub CLI", "gh.exe"),
		filepath.Join(os.Getenv("LocalAppData"), "Programs", "GitHub CLI", "gh.exe"),
	}
	for _, c := range candidates {
		if c != "" {
			if _, err := os.Stat(c); err == nil {
				return c, nil
			}
		}
	}

	return "", fmt.Errorf("не удалось автоматически найти GitHub CLI (gh). Установите gh или укажите путь через 'gitcontrol config set gh.bin <путь>'")
}

func isGitHubServer(server string) bool {
	normalized := strings.ToLower(strings.TrimRight(strings.TrimSpace(server), "/"))
	return normalized == "" || normalized == "https://github.com" || normalized == "http://github.com"
}

// --- Команда init ---

func cmdInit(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("использование: init <name_repo> [directory] [orgname]")
	}

	repoName := args[0]
	targetDir := "."
	orgName := ""

	if len(args) >= 2 && args[1] != "" {
		targetDir = args[1]
	}
	if len(args) >= 3 && args[2] != "" {
		orgName = args[2]
	}

	if targetDir == "." {
		cwd, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("не удалось получить текущую директорию: %w", err)
		}
		targetDir = cwd
	} else {
		if err := os.MkdirAll(targetDir, 0o755); err != nil {
			return fmt.Errorf("не удалось создать директорию '%s': %w", targetDir, err)
		}
	}

	cfg, _, err := loadConfig()
	if err != nil {
		return err
	}

	if out, initErr := runGit(targetDir, "init"); initErr != nil {
		if out != "" {
			fmt.Println(out)
		}
		return fmt.Errorf("ошибка git init: %w", initErr)
	}

	hasFiles, err := hasDirectoryContent(targetDir)
	if err != nil {
		return err
	}
	if hasFiles {
		if _, revErr := runGit(targetDir, "rev-parse", "--verify", "HEAD"); revErr != nil {
			if out, addErr := runGit(targetDir, "add", "."); addErr == nil {
				if out != "" {
					fmt.Println(out)
				}
				if commitOut, commitErr := runGit(targetDir, "commit", "-m", "Initial commit"); commitErr != nil {
					if commitOut != "" {
						fmt.Println(commitOut)
					}
					return fmt.Errorf("не удалось выполнить начальный коммит: %w", commitErr)
				}
			}
		}
	}

	if !isGitHubServer(cfg.GitServer) {
		return fmt.Errorf("параметр git.server задан как '%s' (не https://github.com), поэтому публикация через gh.bin недоступна", cfg.GitServer)
	}

	ghPath, err := resolveGHBinary(cfg.GHBin)
	if err != nil {
		return err
	}

	fullRepoName := repoName
	if orgName != "" {
		fullRepoName = orgName + "/" + repoName
	}

	ghArgs := []string{"repo", "create", fullRepoName, "--private", "--source=.", "--remote=origin"}
	if hasFiles {
		ghArgs = append(ghArgs, "--push")
	}

	ghCmd := exec.Command(ghPath, ghArgs...)
	ghCmd.Dir = targetDir
	out, ghErr := ghCmd.CombinedOutput()
	output := strings.TrimSpace(string(out))
	if output != "" {
		fmt.Println(output)
	}
	if ghErr != nil {
		return fmt.Errorf("ошибка публикации репозитория '%s' через gh: %w", fullRepoName, ghErr)
	}

	fmt.Printf("Репозиторий '%s' инициализирован в '%s' и опубликован на GitHub (private)\n", fullRepoName, targetDir)
	return nil
}

func hasDirectoryContent(dir string) (bool, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false, err
	}
	for _, entry := range entries {
		if entry.Name() == ".git" {
			continue
		}
		return true, nil
	}
	return false, nil
}

// --- Остальные команды Git ---

func runGit(dir string, args ...string) (string, error) {
	c := exec.Command("git", args...)
	if dir != "" {
		c.Dir = dir
	}
	out, err := c.CombinedOutput()
	output := strings.TrimSpace(string(out))
	if err != nil {
		if output != "" {
			return output, fmt.Errorf("%w: %s", err, output)
		}
		return output, err
	}
	return output, nil
}

func repoDirFromURL(rawURL string) string {
	trimmed := strings.TrimSuffix(rawURL, "/")
	trimmed = strings.TrimSuffix(trimmed, ".git")
	parts := strings.Split(trimmed, "/")
	name := parts[len(parts)-1]
	if idx := strings.LastIndex(name, ":"); idx != -1 && !strings.Contains(name, "/") {
		name = name[idx+1:]
	}
	if name == "" {
		return "repo"
	}
	return name
}

func currentBranch(dir string) (string, error) {
	out, err := runGit(dir, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return "", err
	}
	if out == "HEAD" {
		return "", fmt.Errorf("репозиторий в состоянии detached HEAD")
	}
	return out, nil
}

func cmdClone(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("укажите <url> репозитория")
	}
	gitArgs := []string{"clone", args[0]}
	if len(args) >= 2 {
		gitArgs = append(gitArgs, args[1])
	}
	out, err := runGit("", gitArgs...)
	if out != "" {
		fmt.Println(out)
	}
	return err
}

func cmdCloneAndSwitchBranch(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("использование: clone-and-switch-branch <url> <branch>")
	}
	url, branch := args[0], args[1]
	targetDir := repoDirFromURL(url)

	if out, err := runGit("", "clone", url, targetDir); err != nil {
		if out != "" {
			fmt.Println(out)
		}
		return err
	}

	if _, err := runGit(targetDir, "checkout", branch); err != nil {
		if out, createErr := runGit(targetDir, "checkout", "-b", branch); createErr != nil {
			if out != "" {
				fmt.Println(out)
			}
			return createErr
		}
	}

	fmt.Printf("Репозиторий склонирован в '%s', активная ветка: '%s'\n", targetDir, branch)
	return nil
}

func cmdChangeBranch(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("укажите имя ветки: change-branch <branch>")
	}
	branch := args[0]

	if _, err := runGit("", "checkout", branch); err == nil {
		fmt.Printf("Переключено на локальную ветку '%s'\n", branch)
		return nil
	}

	_, _ = runGit("", "fetch", "origin", branch)
	if _, err := runGit("", "checkout", "-b", branch, "--track", "origin/"+branch); err == nil {
		fmt.Printf("Создана и переключена ветка '%s' (отслеживает origin/%s)\n", branch, branch)
		return nil
	}

	if out, createErr := runGit("", "checkout", "-b", branch); createErr != nil {
		if out != "" {
			fmt.Println(out)
		}
		return fmt.Errorf("не удалось переключиться или создать ветку '%s': %w", branch, createErr)
	}

	fmt.Printf("Создана и переключена новая локальная ветка '%s'\n", branch)
	return nil
}

func cmdPush(args []string) error {
	branch := ""
	if len(args) >= 1 {
		branch = args[0]
	} else {
		var err error
		branch, err = currentBranch("")
		if err != nil {
			return err
		}
	}

	out, err := runGit("", "push", "-u", "origin", branch)
	if out != "" {
		fmt.Println(out)
	}
	if err != nil {
		return err
	}
	fmt.Printf("Ветка '%s' отправлена в origin\n", branch)
	return nil
}

func cmdMerge(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("укажите целевую ветку: merge <branch>")
	}
	targetBranch := args[0]

	sourceBranch, err := currentBranch("")
	if err != nil {
		return err
	}
	if sourceBranch == targetBranch {
		return fmt.Errorf("текущая ветка уже '%s'", targetBranch)
	}

	if _, err := runGit("", "checkout", targetBranch); err != nil {
		return fmt.Errorf("не удалось перейти на ветку '%s': %w", targetBranch, err)
	}

	out, err := runGit("", "merge", sourceBranch)
	if out != "" {
		fmt.Println(out)
	}
	if err != nil {
		return fmt.Errorf("ошибка слияния '%s' в '%s': %w", sourceBranch, targetBranch, err)
	}

	fmt.Printf("Изменения из '%s' влиты в '%s'\n", sourceBranch, targetBranch)
	return nil
}

func cmdPull(args []string) error {
	gitArgs := append([]string{"pull"}, args...)
	out, err := runGit("", gitArgs...)
	if out != "" {
		fmt.Println(out)
	}
	return err
}

func cmdFetch(args []string) error {
	gitArgs := []string{"fetch", "--all", "--prune"}
	gitArgs = append(gitArgs, args...)
	out, err := runGit("", gitArgs...)
	if out != "" {
		fmt.Println(out)
	}
	return err
}