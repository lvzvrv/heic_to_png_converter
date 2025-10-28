package main

import (
	"fmt"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/jdeng/goheif"
)

func askUserForPath() string {
	var path string
	fmt.Println("Введите путь к папке с фотографиями:")
	fmt.Scanln(&path)
	return path
}

func isValidDir(path string) bool {
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		fmt.Println("Такой папки не существует!")
		return false
	}
	if !info.IsDir() {
		fmt.Println("Это не папка!")
		return false
	}
	return true
}

func createOutputDir(path string) string {
	outputDir := filepath.Join(path, "converted")
	err := os.MkdirAll(outputDir, 0755)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("Создана папка для сохранения: ", outputDir)
	return outputDir
}

func convertHeicToPng(inputPath, outputPath string) error {
	file, err := os.Open(inputPath)
	if err != nil {
		return fmt.Errorf("Ошибка открытия файла: %v", err)
	}
	defer file.Close()

	img, err := goheif.Decode(file)
	if err != nil {
		return fmt.Errorf("Ошибка декодирования HEIC: %v", err)
	}
	out, err := os.Create(outputPath)
	if err != nil {
		return fmt.Errorf("Ошибка создания PNG: %v", err)
	}
	defer out.Close()
	err = png.Encode(out, img)
	if err != nil {
		return fmt.Errorf("ошибка записи PNG: %v", err)
	}

	return nil
}

func convertAllHeicToPng(inputDir, outputDir string) {
	entries, err := os.ReadDir(inputDir)
	if err != nil {
		log.Fatal(err)
	}

	// 1️⃣ Собираем все HEIC-файлы
	var files []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if ext == ".heic" {
			files = append(files, filepath.Join(inputDir, entry.Name()))
		}
	}

	if len(files) == 0 {
		fmt.Println("HEIC-файлы не найдены.")
		return
	}

	fmt.Printf("Найдено %d файлов .HEIC. Начинаю конвертацию...\n\n", len(files))

	// 2️⃣ Настраиваем параллелизм
	concurrency := runtime.NumCPU()         // количество одновременно работающих горутин
	sem := make(chan struct{}, concurrency) // семафор
	var wg sync.WaitGroup                   // ждём завершения всех задач
	var okCount, failCount int64            // счётчики успехов/ошибок

	// 3️⃣ Запускаем конвертацию
	for _, inputFile := range files {
		inputFile := inputFile // важно "замкнуть" переменную цикла
		name := filepath.Base(inputFile)
		ext := strings.ToLower(filepath.Ext(name))
		outputFile := filepath.Join(outputDir, strings.TrimSuffix(name, ext)+".png")

		wg.Add(1)
		sem <- struct{}{} // занять слот
		go func() {
			defer wg.Done()
			defer func() { <-sem }() // освободить слот

			fmt.Printf("Конвертируется: %s → %s\n", name, filepath.Base(outputFile))
			if err := convertHeicToPng(inputFile, outputFile); err != nil {
				fmt.Printf("❌ Ошибка при конвертации %s: %v\n", name, err)
				atomic.AddInt64(&failCount, 1)
			} else {
				fmt.Printf("✅ Успешно: %s\n", name)
				atomic.AddInt64(&okCount, 1)
			}
		}()
	}

	wg.Wait() // ждём завершения всех горутин

	// 4️⃣ Итог
	fmt.Printf("\nГотово! Успешно: %d | Ошибок: %d\n", okCount, failCount)
}

func main() {
	path := askUserForPath()
	if !isValidDir(path) {
		return
	}
	fmt.Printf("Указанный путь: %s содержит следующие фото .HEIC:\n", path)

	outputDir := createOutputDir(path)

	convertAllHeicToPng(path, outputDir)

}
