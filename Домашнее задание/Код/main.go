package main

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Expense хранит одну операцию; сумма задается целым числом копеек.
// Теги json определяют имена полей при сохранении в файл.
type Expense struct {
	Date     string `json:"date"`
	Category string `json:"category"`
	Kopecks  int64  `json:"kopecks"`
}

const fileName = "expenses.json"
const maxAmount int64 = 1_000_000_000 // 10 млн рублей на операцию.
const maxRecords = 10_000             // Ограничивает размер учебной базы.

// Допускаются рубли и одна или две цифры копеек через точку или запятую.
var amountPattern = regexp.MustCompile(`^[0-9]{1,8}([.,][0-9]{1,2})?$`)

// parseAmount переводит текст в копейки и сообщает о неверном формате.
func parseAmount(s string) (int64, error) {
	if !amountPattern.MatchString(s) {
		return 0, fmt.Errorf("сумма: введите число, например 125.50")
	}
	// Нормализуем разделитель. Регулярное выражение уже проверило цифры.
	parts := strings.Split(strings.ReplaceAll(s, ",", "."), ".")
	// Не более восьми цифр гарантируют отсутствие переполнения ParseInt.
	rubles, _ := strconv.ParseInt(parts[0], 10, 64)
	var cents int64
	if len(parts) == 2 {
		// 12.5 означает 12 рублей 50 копеек.
		fraction := (parts[1] + "0")[:2]
		cents, _ = strconv.ParseInt(fraction, 10, 64)
	}
	// Вычисления остаются целочисленными на всех этапах.
	value := rubles*100 + cents
	if value <= 0 || value > maxAmount {
		return 0, fmt.Errorf("сумма должна быть от 0.01 до 10000000.00")
	}
	return value, nil
}

// Проверка применяется и к аргументам, и к данным из JSON.
func validate(e Expense) error {
	// В Go формат даты задается эталонной датой 2 января 2006 года.
	d, err := time.Parse("2006-01-02", e.Date)
	if err != nil || d.Format("2006-01-02") != e.Date {
		return fmt.Errorf("дата: требуется существующая дата ГГГГ-ММ-ДД")
	}
	// Строка из пробелов не является осмысленным названием категории.
	if strings.TrimSpace(e.Category) == "" {
		return fmt.Errorf("категория не должна быть пустой")
	}
	if e.Kopecks <= 0 || e.Kopecks > maxAmount {
		return fmt.Errorf("недопустимая сумма в записи")
	}
	return nil
}

// Отсутствие файла означает первый запуск. Другие ошибки возвращаются выше.
func load() ([]Expense, error) {
	data, err := os.ReadFile(fileName)
	if os.IsNotExist(err) {
		return []Expense{}, nil
	}
	if err != nil {
		return nil, err
	}
	// Unmarshal восстанавливает срез структур по JSON-тегам полей.
	var entries []Expense
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, fmt.Errorf("поврежден JSON: %w", err)
	}
	if len(entries) > maxRecords {
		return nil, fmt.Errorf("слишком много записей")
	}
	// Проверяем также файл: его содержимое могло быть изменено вручную.
	for _, e := range entries {
		if err := validate(e); err != nil {
			return nil, err
		}
	}
	return entries, nil
}

// Сначала пишем временный файл, затем заменяем основную базу.
// defer удаляет временный файл и при выходе из-за ошибки.
func save(entries []Expense) error {
	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(".", "expenses-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, writeErr := tmp.Write(data)
	closeErr := tmp.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	// Основной файл заменяется только после успешных записи и закрытия.
	return os.Rename(tmp.Name(), fileName)
}

// Целочисленные деление и остаток дают точное денежное представление.
func money(n int64) string {
	return fmt.Sprintf("%d.%02d", n/100, n%100)
}

// run отделяет логику команд от завершения процесса, что удобно для тестов.
func run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("команды: add ДАТА КАТЕГОРИЯ СУММА | list | summary")
	}
	entries, err := load()
	if err != nil {
		return err
	}
	// switch выбирает сценарий; каждая ошибка сразу возвращается в main.
	switch args[0] {
	case "add":
		if len(args) != 4 {
			return fmt.Errorf("формат: add ГГГГ-ММ-ДД КАТЕГОРИЯ СУММА")
		}
		n, err := parseAmount(args[3])
		if err != nil {
			return err
		}
		// Удаляем пробелы по краям категории перед проверкой и сохранением.
		e := Expense{args[1], strings.TrimSpace(args[2]), n}
		if err := validate(e); err != nil {
			return err
		}
		if len(entries) >= maxRecords {
			return fmt.Errorf("достигнут лимит в 10000 записей")
		}
		// append возвращает обновленный срез, который передаем в save.
		if err := save(append(entries, e)); err != nil {
			return err
		}
		fmt.Printf("Добавлено: %s | %s | %s руб.\n",
			e.Date, e.Category, money(e.Kopecks))
	case "list", "summary":
		if len(args) != 1 {
			return fmt.Errorf("эта команда не принимает аргументы")
		}
		if len(entries) == 0 {
			fmt.Println("Расходов пока нет.")
			return nil
		}
		if args[0] == "list" {
			for i, e := range entries {
				fmt.Printf("%d. %s | %s | %s руб.\n",
					i+1, e.Date, e.Category, money(e.Kopecks))
			}
			return nil
		}
		// map накапливает суммы по категориям, срез задает порядок вывода.
		totals := make(map[string]int64)
		var total int64
		// При заданных лимитах сумма не превосходит 10^13 копеек.
		for _, e := range entries {
			totals[e.Category] += e.Kopecks
			total += e.Kopecks
		}
		keys := make([]string, 0, len(totals))
		for key := range totals {
			keys = append(keys, key)
		}
		// Порядок обхода map не определен, поэтому сортируем срез ключей.
		sort.Strings(keys)
		for _, key := range keys {
			fmt.Printf("%s: %s руб.\n", key, money(totals[key]))
		}
		fmt.Printf("Итого: %s руб.\n", money(total))
	default:
		return fmt.Errorf("неизвестная команда %q", args[0])
	}
	return nil
}

func main() {
	// Ошибки выводятся в stderr; ненулевой код доступен оболочке.
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "Ошибка:", err)
		os.Exit(1)
	}
}
