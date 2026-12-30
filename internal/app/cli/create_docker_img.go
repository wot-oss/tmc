package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/wot-oss/tmc/internal/model"
	"github.com/wot-oss/tmc/internal/repos"
)

func CreateDockerImage(ctx context.Context, repo *model.RepoSpec, imageTag string, outputFile string, format string, inputName, inputMaintainer, inputVersion string) error {
	defer func() {
		fmt.Println("Cleaning up ./docker_context directory")
		if err := os.RemoveAll("./docker_context/"); err != nil {
			fmt.Printf("Warning: Failed to remove ./docker_context/: %v\n", err)
		}
	}()

	configuredRepos, err := repos.ReadConfig()
	if err != nil {
		return fmt.Errorf("failed to read repository config: %w", err)
	}
	if err := prepareDockerRepos(repo, configuredRepos); err != nil {
		return err
	}
	fmt.Println("Writing updated repos to config.json")
	if err := writeUpdatedConfig(configuredRepos, "./docker_context/config/config.json"); err != nil {
		return fmt.Errorf("failed to write updated config: %w", err)
	}
	if err := copyDirectory("./docker/", "./docker_context/"); err != nil {
		return fmt.Errorf("failed to copy Docker files: %w", err)
	}
	return buildAndSaveDockerImage(imageTag, outputFile, inputName, inputMaintainer, inputVersion)
}

func prepareDockerRepos(repo *model.RepoSpec, configuredRepos map[string]map[string]interface{}) error {
	fmt.Println("Processing repositories")
	for name, configuredRepo := range configuredRepos {
		if repo.RepoName() != "" && name != repo.RepoName() {
			continue
		}
		if err := copyConfiguredRepo(name, configuredRepo); err != nil {
			return err
		}
	}
	return nil
}

func copyConfiguredRepo(name string, configuredRepo map[string]interface{}) error {
	repoType, _ := configuredRepo["type"].(string)
	switch repoType {
	case "file":
		fmt.Printf("Copying local file/directory for repo: %s\n", name)
		if err := copyLocalRepo(configuredRepo["loc"].(string), "./docker_context/data/"+name); err != nil {
			return fmt.Errorf("failed to copy local repo: %w", err)
		}
		configuredRepo["type"] = "file"
		configuredRepo["loc"] = "/docker/repos/" + name
		configuredRepo["description"] = ""
	case "http":
		fmt.Printf("Downloading HTTP repo for: %s\n", name)
		if err := pullRemoteRepo(configuredRepo["loc"].(string), "./docker_context/data/"+name); err != nil {
			return fmt.Errorf("failed to pull remote repo: %w", err)
		}
		configuredRepo["type"] = "file"
		configuredRepo["loc"] = "/docker/repos/" + name
		configuredRepo["description"] = ""
	case "s3":
		return copyS3Repo(name, configuredRepo)
	default:
		return fmt.Errorf("unknown repo type: %s", repoType)
	}
	return nil
}

func copyS3Repo(name string, configuredRepo map[string]interface{}) error {
	bucket, ok := configuredRepo["aws_bucket"].(string)
	if !ok {
		return fmt.Errorf("missing AWS bucket name for repo: %s", name)
	}
	region, ok := configuredRepo["aws_region"].(string)
	if !ok {
		return fmt.Errorf("missing AWS region for repo: %s", name)
	}
	accessKey, ok := configuredRepo["aws_access_key_id"].(string)
	if !ok {
		return fmt.Errorf("missing AWS access key ID for repo: %s", name)
	}
	secret, ok := configuredRepo["aws_secret_access_key"].(string)
	if !ok {
		return fmt.Errorf("missing AWS secret access key for repo: %s", name)
	}
	endpoint, ok := configuredRepo["aws_endpoint"].(string)
	if !ok {
		return fmt.Errorf("missing AWS endpoint for repo: %s", name)
	}
	cmd := exec.Command("aws", "s3", "cp", "s3://"+bucket, "./docker_context/data/"+name, "--recursive")
	cmd.Env = append(os.Environ(),
		"AWS_ACCESS_KEY_ID="+accessKey,
		"AWS_SECRET_ACCESS_KEY="+secret,
		"AWS_DEFAULT_REGION="+region,
		"AWS_ENDPOINT_URL="+endpoint,
	)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	fmt.Printf("Executing s3 cp command: %s %v\n", cmd.Path, cmd.Args)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("S3 copy failed for repo %s: %w", name, err)
	}
	return nil
}

func buildAndSaveDockerImage(imageTag, outputFile, inputName, inputMaintainer, inputVersion string) error {
	imageName := inputName
	if imageName == "" {
		imageName = "W3C Thing Model Catalog"
	}

	imageMaintainer := inputMaintainer
	if imageMaintainer == "" {
		imageMaintainer = "https://github.com/wot-oss"
	}

	imageVersion := inputVersion
	if imageVersion == "" {
		imageVersion = "latest"
	}
	checkCmd := exec.Command("docker", "images", "-q", imageTag)
	output, err := checkCmd.Output()
	if err != nil {
		fmt.Printf("Warning: Could not check for existing image (%s). Error: %v\n", imageTag, err)
	} else if len(strings.TrimSpace(string(output))) > 0 {
		deleteCmd := exec.Command("docker", "rmi", "-f", imageTag)
		deleteOutput, deleteErr := deleteCmd.CombinedOutput()
		if deleteErr != nil {
			fmt.Printf("Error deleting existing image '%s': %v\nOutput: %s\n", imageTag, deleteErr, string(deleteOutput))
		}
	}

	buildArgs := []string{
		"--build-arg", fmt.Sprintf("NAME=\"%s\"", imageName),
		"--build-arg", fmt.Sprintf("MAINTAINER=\"%s\"", imageMaintainer),
		"--build-arg", fmt.Sprintf("VERSION=\"%s\"", imageVersion),
	}
	buildCmdArgs := []string{
		"build",
		"--no-cache",
		"-t", imageTag,
	}
	buildCmdArgs = append(buildCmdArgs, buildArgs...)
	buildCmdArgs = append(buildCmdArgs, "./docker_context", "-f", "./docker_context/Dockerfile_localdeployment")

	fmt.Println("Building Docker image")
	buildCmd := exec.Command("docker", buildCmdArgs...)

	var cleanEnv []string
	for _, env := range os.Environ() {
		if !strings.HasPrefix(env, "DOCKER_BUILDKIT=") {
			cleanEnv = append(cleanEnv, env)
		}
	}
	buildCmd.Env = append(cleanEnv, "DOCKER_BUILDKIT=0")

	buildCmd.Stdout = os.Stdout
	buildCmd.Stderr = os.Stderr
	if err := buildCmd.Run(); err != nil {
		return fmt.Errorf("failed to build Docker image: %w", err)
	}

	saveCmd := exec.Command("docker", "save", "-o", outputFile, imageTag)
	saveCmd.Stdout = os.Stdout
	saveCmd.Stderr = os.Stderr
	if err := saveCmd.Run(); err != nil {
		return fmt.Errorf("failed to save Docker image: %w", err)
	}
	fmt.Println("\nSaved docker image to tarball " + outputFile)
	return nil
}

func writeUpdatedConfig(repos map[string]map[string]interface{}, configPath string) error {
	updatedConfig := map[string]interface{}{
		"repos": repos,
	}
	configPath = filepath.Clean(configPath)
	if _, err := os.Stat(filepath.Dir(configPath)); os.IsNotExist(err) {
		if err := os.MkdirAll(filepath.Dir(configPath), 0770); err != nil {
			return fmt.Errorf("failed to create config directory: %w", err)
		}
	} else if err != nil {
		return fmt.Errorf("failed to access config directory: %w", err)
	}
	file, err := os.Create(configPath)
	if err != nil {
		return fmt.Errorf("failed to open config.json for writing: %w", err)
	}
	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	encodeErr := encoder.Encode(updatedConfig)
	closeErr := file.Close()
	if encodeErr != nil {
		return fmt.Errorf("failed to encode config.json: %w", encodeErr)
	}
	if closeErr != nil {
		return fmt.Errorf("failed to close config.json: %w", closeErr)
	}
	fmt.Println("Successfully updated config.json.")
	return nil
}

func copyLocalRepo(src, dest string) error {
	src = filepath.Clean(src)
	dest = filepath.Clean(dest)
	info, err := os.Stat(src)
	if err != nil {
		return fmt.Errorf("source path error: %w", err)
	}
	if info.IsDir() {
		return copyDirectory(src, dest)
	} else {
		return copyFile(src, dest)
	}
}

func copyFile(src, dest string) error {
	srcFile, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("failed to open source file: %w", err)
	}
	content, readErr := io.ReadAll(srcFile)
	closeErr := srcFile.Close()
	if err := errors.Join(readErr, closeErr); err != nil {
		return fmt.Errorf("failed to read or close source file '%s': %w", src, err)
	}
	convertedContent := strings.ReplaceAll(string(content), "\r\n", "\n")
	if err := os.WriteFile(dest, []byte(convertedContent), 0644); err != nil {
		return fmt.Errorf("failed to write converted content to destination file '%s': %w", dest, err)
	}
	srcInfo, err := os.Stat(src)
	if err != nil {
		return fmt.Errorf("failed to stat source file: %w", err)
	}
	return os.Chmod(dest, srcInfo.Mode())
}

func copyDirectory(src, dest string) error {
	if err := os.MkdirAll(dest, os.ModePerm); err != nil {
		return fmt.Errorf("failed to create destination directory: %w", err)
	}

	entries, err := os.ReadDir(src)
	if err != nil {
		return fmt.Errorf("failed to read source directory: %w", err)
	}

	for _, entry := range entries {
		srcPath := filepath.Join(src, entry.Name())
		destPath := filepath.Join(dest, entry.Name())

		if entry.IsDir() {
			if err := copyDirectory(srcPath, destPath); err != nil {
				return fmt.Errorf("failed to copy subdirectory: %w", err)
			}
		} else {
			if err := copyFile(srcPath, destPath); err != nil {
				return fmt.Errorf("failed to copy file: %w", err)
			}
		}
	}
	return nil
}

func pullRemoteRepo(url, dest string) error {
	cmd := exec.Command("git", "clone", formatGitHubURL(url), dest)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	fmt.Printf("Attempting to clone repository from '%s' into '%s'\n", formatGitHubURL(url), dest)

	err := cmd.Run()
	if err != nil {
		return fmt.Errorf("failed to clone repository '%s' into '%s': %w\nGit Stdout: %s\nGit Stderr: %s", formatGitHubURL(url), dest, err, stdout.String(), stderr.String())
	}

	fmt.Printf("Successfully cloned repository to '%s'.\n", dest)
	if stdout.Len() > 0 {
		fmt.Printf("Git output: %s\n", stdout.String())
	}

	return nil
}

func formatGitHubURL(url string) string {
	if strings.Contains(url, "raw.githubusercontent.com") {
		url = strings.Replace(url, "raw.githubusercontent.com", "github.com", 1)
		url = strings.Replace(url, "/refs/heads/main", ".git", 1)
	}
	return url
}
