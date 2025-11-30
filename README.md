# packrat

A tool to compress and back up old folders.

It scans a specified directory for folders older than a given number of months,
compresses them into a single zip file, and moves the zip file to a backup location.
After successful backup, the original folders are deleted.

## Features
- Configurable scan path, backup path, and age threshold via command-line flags.

## Usage
Build the project:
```bash
go build
```

Run the executable with desired flags:
```bash
./packrat -scan="/path/to/scan" -backup="/path/to/backup" -age=6
```
