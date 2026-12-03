package photostore

func IsPictureFolder(name string) bool {
	return name == folderName || name == capturedFolderName
}
