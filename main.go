package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	cmd := os.Args[1]
	args := os.Args[2:]

	var err error
	switch cmd {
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
  gitcontrol clone <url> [dir]                    Клонировать репозиторий
  gitcontrol clone-and-switch-branch <url> <branch> Клонировать и переключиться на ветку
  gitcontrol change-branch <branch>               Переключиться на ветку
  gitcontrol push <branch>                        Запушить ветку в origin (GitHub)
  gitcontrol merge <branch>                       Слить изменения текущей ветки в <branch>
  gitcontrol pull                                 Получить и влить изменения (git pull)
  gitcontrol fetch                                Получить данные с удалённого репозитория (git fetch)`)
}

// runGit запускает команду git в указанной директории (если dir == "", то в текущей)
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

// repoDirFromURL извлекает имя папки из URL репозитория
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

	// Пробуем переключиться на существующую ветку или создать новую от текущей позиции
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

	if _, err := runGit("", "checkout", branch); err != nil {
		// Если локальной ветки нет, пробуем создать и отслеживать удалённую origin/<branch>
		if out, trackErr := runGit("", "checkout", "-b", branch, "--track", "origin/"+branch); trackErr != nil {
			if out != "" {
				fmt.Println(out)
			}
			return fmt.Errorf("не удалось переключиться на ветку '%s': %w", branch, trackErr)
		}
	}

	fmt.Printf("Переключено на ветку '%s'\n", branch)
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