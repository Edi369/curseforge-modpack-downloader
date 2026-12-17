package main

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"time"
)

var (
	X_API_KEY = os.Getenv("X_API_KEY")
)

type CurseForgeResponse struct {
	Data FileData `json:"data"`
}

type FileData struct {
	ID                             int       `json:"id"`
	DateCreated                    time.Time `json:"dateCreated"`
	DateModified                   time.Time `json:"dateModified"`
	DisplayName                    string    `json:"displayName"`
	DownloadUrl                    string    `json:"downloadUrl"`
	FileLength                     int64     `json:"fileLength"`
	FileName                       string    `json:"fileName"`
	Status                         int       `json:"status"`
	ProjectID                      int       `json:"projectId"`
	GameVersions                   []string  `json:"gameVersions"`
	GameVersionTypeIDs             []int     `json:"gameVersionTypeIds"`
	ReleaseType                    int       `json:"releaseType"`
	TotalDownloads                 int64     `json:"totalDownloads"`
	User                           User      `json:"user"`
	AdditionalFilesCount           int       `json:"additionalFilesCount"`
	HasServerPack                  bool      `json:"hasServerPack"`
	AdditionalServerPackFilesCount int       `json:"additionalServerPackFilesCount"`
	IsEarlyAccessContent           bool      `json:"isEarlyAccessContent"`
	IsCompatibleWithClient         bool      `json:"isCompatibleWithClient"`
}

func (f *FileData) DownloadFile(folder string) error {
	if folder != "" {
		folder = folder + "/"
	}

	if _, err := os.Stat(folder); err != nil {
		if os.IsNotExist(err) {
			err := os.MkdirAll(folder, 0755)
			if err != nil {
				return err
			}
		}
	}

	if f.DownloadUrl == "" {
		fmt.Println("improvising a download url")
		f.DownloadUrl = mediaFilez(strconv.Itoa(f.ID), f.FileName)
	}

	respFile, err := http.Get(f.DownloadUrl)
	if err != nil {
		return err
	}
	defer respFile.Body.Close()

	file, err := os.Create(folder + f.FileName)
	defer file.Close()

	io.Copy(file, respFile.Body)

	return nil
}

type User struct {
	Username        string `json:"username"`
	ID              int    `json:"id"`
	TwitchAvatarURL string `json:"twitchAvatarUrl"`
	DisplayName     string `json:"displayName"`
}

func ReadManifestZip(path string) ([]byte, error) {
	archive, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}

	for _, f := range archive.File {
		if f.Name != "manifest.json" {
			continue
		}

		manifest, _ := f.Open()
		defer manifest.Close()

		buffer := make([]byte, f.UncompressedSize64)
		manifest.Read(buffer)
		return buffer, nil
	}

	return nil, errors.New("no Manifest.json found in archive")
}

type FileStruct struct {
	ProjectID int  `json:"projectId"`
	FileID    int  `json:"fileId"`
	Required  bool `json:"required"`
	IsLocked  bool `json:"isLocked"`
}

func (f *FileStruct) RequestApi() (CurseForgeResponse, error) {
	req, err := http.NewRequest("GET", apiV1CurseForge(f.ProjectID, f.FileID), nil)
	if err != nil {
		return CurseForgeResponse{}, err
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("x-api-key", X_API_KEY)

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return CurseForgeResponse{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return CurseForgeResponse{}, errors.New(string(bodyBytes))
	}

	var response CurseForgeResponse

	err = json.NewDecoder(resp.Body).Decode(&response)
	if err != nil {
		return CurseForgeResponse{}, err
	}

	return response, nil
}

func (f *FileStruct) DownloadFile(folder string) error {
	apiResponse, err := f.RequestApi()
	if err != nil {
		return err
	}

	err = apiResponse.Data.DownloadFile(folder)
	if err != nil {
		return err
	}

	return nil
}

type ManifestData struct {
	Files []FileStruct `json:"files"`
}

func apiV1CurseForge(projectId int, fileId int) string {
	return fmt.Sprintf("https://api.curseforge.com/v1/mods/%d/files/%d", projectId, fileId)
}

func mediaFilez(fileId string, fileName string) string {
	first4Id := fileId[:4]
	restId := fileId[4:]
	return fmt.Sprintf("https://mediafilez.forgecdn.net/files/%s/%s/%s", first4Id, restId, fileName)
}

func main() {
	if len(os.Args) < 2 {

		fmt.Printf("Usage: %s <zipPath>\n", os.Args[0])
		os.Exit(1)
	}

	zipPath := os.Args[1]

	data, err := ReadManifestZip(zipPath)
	if err != nil {
		panic(err)
	}

	var manifestData ManifestData

	err = json.Unmarshal(data, &manifestData)
	if err != nil {
		panic(err)
	}

	for _, file := range manifestData.Files {

		fmt.Printf("fileId: %d, projectId: %d\n", file.FileID, file.ProjectID)

		if err = file.DownloadFile("mods"); err != nil {
			fmt.Println("Error downloading mod!! error:")
			fmt.Println(err)
		}
	}
}
