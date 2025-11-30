package main

import (
	"archive/zip"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"time"
)

// printUsage displays usage information for the application
func printUsage() {
	fmt.Printf("packrat - Archive old folders\n\n")
	fmt.Printf("Usage: %s -scan <path> -backup <path> [-age <months>] [-help]\n\n", os.Args[0])
	fmt.Printf("Required arguments:\n")
	fmt.Printf("  -scan <path>      Path to scan for folders\n")
	fmt.Printf("  -backup <path>    Path to store the zip file\n\n")
	fmt.Printf("Optional arguments:\n")
	fmt.Printf("  -age <months>     Minimum age in months for folders to be compressed (default: 12)\n")
	fmt.Printf("  -help             Show this usage information\n\n")
	fmt.Printf("Examples:\n")
	fmt.Printf("  %s -scan \"C:\\Projects\" -backup \"C:\\Backup\"\n", os.Args[0])
	fmt.Printf("  %s -scan \"C:\\Projects\" -backup \"C:\\Backup\" -age 6\n", os.Args[0])
}

func main() {
	// Define command-line flags
	scanPath := flag.String("scan", "", "Path to scan for folders (required)")
	backupPath := flag.String("backup", "", "Path to store the zip file (required)")
	ageMonths := flag.Int("age", 12, "Minimum age in months for folders to be compressed (default: 12)")
	help := flag.Bool("help", false, "Show usage information")

	flag.Parse()

	// Show help if requested or if required arguments are missing
	if *help || *scanPath == "" || *backupPath == "" {
		printUsage()
		return
	}

	// Validate paths
	if _, err := os.Stat(*scanPath); os.IsNotExist(err) {
		log.Fatalf("Scan path does not exist: %s", *scanPath)
	}

	// Ensure the backup path exists
	if err := os.MkdirAll(*backupPath, 0755); err != nil {
		log.Fatalf("Failed to create backup path directory: %v", err)
	}

	fmt.Printf("Configuration:\n")
	fmt.Printf("- Scan path: %s\n", *scanPath)
	fmt.Printf("- Backup path: %s\n", *backupPath)
	fmt.Printf("- Age threshold: %d months\n\n", *ageMonths)

	// Find folders older than specified age
	oldFolders, err := findOldFolders(*scanPath, *ageMonths)
	if err != nil {
		log.Fatalf("Failed to find old folders: %v", err)
	}

	if len(oldFolders) == 0 {
		fmt.Println("No folders older than 1 year found.")
		return
	}

	// Calculate total size of folders before compression
	fmt.Println("Calculating total size of folders...")
	totalSize, err := calculateTotalSize(oldFolders)
	if err != nil {
		log.Fatalf("Failed to calculate total size: %v", err)
	}

	fmt.Printf("Found %d folders older than 1 year (Total size: %.2f GB):\n", len(oldFolders), float64(totalSize)/(1024*1024*1024))
	for _, folder := range oldFolders {
		folderSize, _ := calculateFolderSize(folder)
		fmt.Printf("  - %s (%.2f GB)\n", folder, float64(folderSize)/(1024*1024*1024))
	}

	// Create zip file with timestamp
	zipFileName := fmt.Sprintf("old_folders_%dmonths_%s.zip", *ageMonths, time.Now().Format("2006-01-02_15-04-05"))
	zipPath := filepath.Join(*backupPath, zipFileName)

	if err := compressFolders(oldFolders, zipPath); err != nil {
		log.Fatalf("Failed to compress folders: %v", err)
	}

	fmt.Printf("\nSuccessfully compressed %d folders into: %s\n", len(oldFolders), zipPath)

	// Verify the zip file was created successfully and is not empty
	if err := verifyZipFile(zipPath); err != nil {
		log.Fatalf("Zip file verification failed, will not delete folders: %v", err)
	}

	// Delete the original folders only after successful compression and verification
	fmt.Println("\nDeleting original folders...")
	deletedCount := 0
	for _, folder := range oldFolders {
		if err := os.RemoveAll(folder); err != nil {
			fmt.Printf("Warning: Failed to delete folder %s: %v\n", folder, err)
		} else {
			fmt.Printf("  Deleted: %s\n", folder)
			deletedCount++
		}
	}

	// Get final zip file size for comparison
	zipFileInfo, _ := os.Stat(zipPath)
	zipSizeGB := float64(zipFileInfo.Size()) / (1024 * 1024 * 1024)
	originalSizeGB := float64(totalSize) / (1024 * 1024 * 1024)
	compressionRatio := (1 - zipSizeGB/originalSizeGB) * 100

	fmt.Printf("\nOperation completed successfully!\n")
	fmt.Printf("- Compressed: %d folders\n", len(oldFolders))
	fmt.Printf("- Deleted: %d folders\n", deletedCount)
	if deletedCount < len(oldFolders) {
		fmt.Printf("- Failed to delete: %d folders (see warnings above)\n", len(oldFolders)-deletedCount)
	}
	fmt.Printf("\nSize Comparison:\n")
	fmt.Printf("- Original total size: %.2f GB\n", originalSizeGB)
	fmt.Printf("- Compressed zip size: %.2f GB\n", zipSizeGB)
	fmt.Printf("- Space saved: %.2f GB (%.1f%% compression)\n", originalSizeGB-zipSizeGB, compressionRatio)
}

// findOldFolders scans for folders in the given path that are older than specified months
func findOldFolders(scanPath string, ageMonths int) ([]string, error) {
	var oldFolders []string
	cutoffDate := time.Now().AddDate(0, -ageMonths, 0) // specified months ago

	entries, err := os.ReadDir(scanPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read directory %s: %w", scanPath, err)
	}

	for _, entry := range entries {
		if entry.IsDir() {
			folderPath := filepath.Join(scanPath, entry.Name())

			// Get the latest modification time for this folder
			latestModTime, err := getLatestModTime(folderPath)
			if err != nil {
				fmt.Printf("Warning: Failed to get modification time for %s: %v\n", folderPath, err)
				continue
			}

			// Check if the folder is older than specified age
			if latestModTime.Before(cutoffDate) {
				oldFolders = append(oldFolders, folderPath)
			}
		}
	}

	return oldFolders, nil
}

// getLatestModTime recursively finds the latest modification time in a folder
func getLatestModTime(folderPath string) (time.Time, error) {
	var latestTime time.Time

	err := filepath.Walk(folderPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			// Skip files/folders that can't be accessed
			return nil
		}

		modTime := info.ModTime()
		if modTime.After(latestTime) {
			latestTime = modTime
		}

		return nil
	})

	if err != nil {
		return time.Time{}, err
	}

	// If no files were found, use the folder's own modification time
	if latestTime.IsZero() {
		folderInfo, err := os.Stat(folderPath)
		if err != nil {
			return time.Time{}, err
		}
		latestTime = folderInfo.ModTime()
	}

	return latestTime, nil
}

// compressFolders compresses multiple folders into a single zip file
func compressFolders(folderPaths []string, zipPath string) error {
	zipFile, err := os.Create(zipPath)
	if err != nil {
		return fmt.Errorf("failed to create zip file: %w", err)
	}
	defer zipFile.Close()

	zipWriter := zip.NewWriter(zipFile)
	defer zipWriter.Close()

	for _, folderPath := range folderPaths {
		if err := addFolderToZip(zipWriter, folderPath); err != nil {
			return fmt.Errorf("failed to add folder %s to zip: %w", folderPath, err)
		}
	}

	return nil
}

// calculateTotalSize calculates the total size of multiple folders
func calculateTotalSize(folderPaths []string) (int64, error) {
	var totalSize int64
	for _, folderPath := range folderPaths {
		size, err := calculateFolderSize(folderPath)
		if err != nil {
			return 0, fmt.Errorf("failed to calculate size of folder %s: %w", folderPath, err)
		}
		totalSize += size
	}
	return totalSize, nil
}

// calculateFolderSize calculates the total size of a folder and all its contents
func calculateFolderSize(folderPath string) (int64, error) {
	var size int64

	err := filepath.Walk(folderPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			// Skip files/folders that can't be accessed but don't fail completely
			return nil
		}

		if !info.IsDir() {
			size += info.Size()
		}
		return nil
	})

	return size, err
}

// verifyZipFile checks that the zip file exists and is not empty
func verifyZipFile(zipPath string) error {
	// Check if file exists
	fileInfo, err := os.Stat(zipPath)
	if err != nil {
		return fmt.Errorf("zip file does not exist: %w", err)
	}

	// Check if file is not empty
	if fileInfo.Size() == 0 {
		return fmt.Errorf("zip file is empty")
	}

	// Try to open and read the zip file to ensure it's valid
	zipReader, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("zip file is corrupted or invalid: %w", err)
	}
	defer zipReader.Close()

	// Check if zip contains at least one file
	if len(zipReader.File) == 0 {
		return fmt.Errorf("zip file contains no files")
	}

	fmt.Printf("Zip file verification passed: %s (%.2f GB, %d files)\n",
		zipPath, float64(fileInfo.Size())/(1024*1024*1024), len(zipReader.File))

	return nil
}

// addFolderToZip adds a folder and all its contents to the zip archive
func addFolderToZip(zipWriter *zip.Writer, folderPath string) error {
	folderName := filepath.Base(folderPath)

	return filepath.Walk(folderPath, func(filePath string, info os.FileInfo, err error) error {
		if err != nil {
			// Skip files that can't be accessed
			fmt.Printf("Warning: Skipping %s due to error: %v\n", filePath, err)
			return nil
		}

		// Get the relative path within the folder
		relPath, err := filepath.Rel(folderPath, filePath)
		if err != nil {
			return err
		}

		// Create the path in the zip (including folder name as root)
		zipPath := filepath.Join(folderName, relPath)
		// Convert Windows paths to forward slashes for zip compatibility
		zipPath = filepath.ToSlash(zipPath)

		if info.IsDir() {
			// Create directory entry in zip
			if zipPath != folderName { // Don't create entry for root folder
				zipPath += "/"
				_, err := zipWriter.Create(zipPath)
				return err
			}
			return nil
		}

		// Add file to zip
		file, err := os.Open(filePath)
		if err != nil {
			fmt.Printf("Warning: Failed to open file %s: %v\n", filePath, err)
			return nil
		}
		defer file.Close()

		zipFile, err := zipWriter.Create(zipPath)
		if err != nil {
			return err
		}

		_, err = io.Copy(zipFile, file)
		if err != nil {
			return fmt.Errorf("failed to copy file content: %w", err)
		}

		return nil
	})
}
