package main

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/olekukonko/tablewriter"
)

var (
	cacheHeaders []string
)

type Expense struct {
	id          int
	description string
	amount      float64
	date        time.Time
	category    string
}

func getUniqID() int {
	expenses, err := readExpenses()
	if err != nil {
		panic(fmt.Sprintf("%v getUniqID", err))
	}
	if len(expenses) == 0 {
		return 1
	}
	return expenses[len(expenses)-1].id + 1
}

func showWarningIfSumMoreLimit(expenses []Expense) {
	currMonth := time.Now()
	sum := summaryExpensesByMonth(currMonth.Month(), expenses)
	currLimit := getLimit(currMonth.Format("01"))
	if currLimit != 0 && sum > currLimit {
		fmt.Println(fmt.Sprintf(
			"WARNING: you exceeded the monthly limit. \nCurrent limit for %s: $%.2f\nCurrent amount in this month: $%.2f",
			currMonth.Month().String(),
			currLimit,
			sum,
		),
		)
	}
}

func Add(description string, amount float64, category string) error {
	expenses, err := readExpenses()
	if err != nil {
		return err
	}
	if amount <= 0 {
		return errors.New("amount must be greater than zero")
	}
	expenses = append(expenses, Expense{
		id:          getUniqID(),
		description: description,
		amount:      amount,
		date:        time.Now(),
		category:    category,
	})

	showWarningIfSumMoreLimit(expenses)

	err = writeExpenses(expenses)
	if err != nil {
		return err
	}

	return nil
}

func Update(id int, description string, amount float64, category string) error {
	expenses, err := readExpenses()
	if err != nil {
		return err
	}
	for i, expense := range expenses {
		if expense.id == id {
			if description != "" {
				expenses[i].description = description
			}
			if amount != -1 {
				if amount < 0 {
					return errors.New("ERROR: update failed, negative amount")
				}
				expenses[i].amount = amount
			}
			if category != "" {
				expenses[i].category = category
			}
		}
	}

	showWarningIfSumMoreLimit(expenses)

	err = writeExpenses(expenses)
	if err != nil {
		return err
	}

	return nil
}

func Delete(id int) error {
	expenses, err := readExpenses()
	if err != nil {
		return err
	}
	for i, expense := range expenses {
		if expense.id == id {
			expenses = append(expenses[:i], expenses[i+1:]...)
			break
		}
	}

	err = writeExpenses(expenses)

	if err != nil {
		return err
	}

	return nil
}

func printExpenses(expenses []Expense) {
	table := tablewriter.NewWriter(os.Stdout)
	table.Header(cacheHeaders)
	table.Bulk(func(row []Expense) [][]string {
		result := make([][]string, len(row))
		for i, expense := range row {
			result[i] = []string{
				strconv.Itoa(expense.id),
				expense.description,
				"$" + strconv.FormatFloat(expense.amount, 'f', 2, 64),
				expense.date.Format("2006-01-02"),
				expense.category,
			}
		}
		return result
	}(expenses))
	table.Render()
}

func summaryExpensesByMonth(month time.Month, expenses []Expense) float64 {
	var sum float64
	for _, expense := range expenses {
		if month == 0 || expense.date.Month() == month {
			sum += expense.amount
		}
	}

	return sum
}

func printSummaryExpensesByMonth(month string) {
	expenses, err := readExpenses()
	if err != nil {
		panic(fmt.Sprintf("%v printSummaryExpensesByMonth", err))
	}
	if month == "0" {
		fmt.Println(fmt.Sprintf("Total expenses: $%.2f", summaryExpensesByMonth(0, expenses)))
	} else {
		monthInt, _ := strconv.Atoi(month)
		monthParseTime := time.Month(monthInt)
		sum := summaryExpensesByMonth(monthParseTime, expenses)
		fmt.Println(fmt.Sprintf("Total expenses for %s: $%.2f", monthParseTime, sum))
	}

	showWarningIfSumMoreLimit(expenses)

}

func filterByCategory(category string) {
	expenses, _ := readExpenses()
	res := make([]Expense, 0)
	for _, expense := range expenses {
		if expense.category == category {
			res = append(res, expense)
		}
	}
	printExpenses(res)
}

func listAllExpenses() {
	expenses, err := readExpenses()
	if err != nil {
		panic(fmt.Sprintf("%v listAllExpenses", err))
	}
	printExpenses(expenses)
}

func setLimit(month string, limit float64) error {
	limits, err := getLimits()
	if err != nil {
		return err
	}
	if limit < 0 {
		return errors.New("ERROR: negative limit")
	}
	limits["limits"][month] = limit

	data, err := json.MarshalIndent(limits, "", "  ")
	if err != nil {
		return err
	}
	err = os.WriteFile("limits.json", data, 0644)
	if err != nil {
		return err
	}
	return nil
}

func getLimits() (map[string]map[string]float64, error) {
	file, err := os.Open("limits.json")
	var limits map[string]map[string]float64

	if os.IsNotExist(err) {
		err = os.WriteFile("limits.json",
			[]byte(`{"limits":{"01":0,"02":0,"03":0,"04":0,"06":0,"07":0,"08":0,"09":0,"10":0,"11":0,"12":0}}`),
			0644)
		if err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	} else {
		defer file.Close()

		decoder := json.NewDecoder(file)
		err = decoder.Decode(&limits)

		if err != nil {
			return nil, err
		}
	}
	return limits, nil
}

func getLimit(month string) float64 {
	limits, err := getLimits()
	if err != nil {
		panic(fmt.Sprintf("%v getLimits", err))
	}
	return limits["limits"][month]
}

func readExpenses() ([]Expense, error) {
	file, err := os.Open("expenses.csv")
	defer file.Close()
	var expenses []Expense

	if os.IsNotExist(err) {
		err = os.WriteFile("expenses.csv", []byte("id,description,amount,date,category"), 0644)
		if err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	} else {
		reader := csv.NewReader(file)
		records, err := reader.ReadAll()
		if err != nil {
			return nil, err
		}
		cacheHeaders = records[0]
		for _, record := range records[1:] {
			id, err := strconv.Atoi(record[0])
			if err != nil {
				return nil, err
			}
			description := record[1]
			amount, err := strconv.ParseFloat(record[2], 64)
			if err != nil {
				return nil, err
			}
			date, err := time.Parse("2006-01-02", record[3])
			if err != nil {
				return nil, err
			}
			category := record[4]
			expenses = append(expenses, Expense{
				id,
				description,
				amount,
				date,
				category,
			})
		}
	}
	return expenses, nil
}

func writeExpenses(expenses []Expense) error {
	file, _ := os.Create("expenses.csv")
	defer file.Close()
	writer := csv.NewWriter(file)
	defer writer.Flush()

	err := writer.Write([]string{"id", "description", "amount", "date", "category"})
	if err != nil {
		return err
	}
	for _, expense := range expenses {
		writer.Write([]string{
			fmt.Sprint(expense.id),
			expense.description,
			fmt.Sprint(expense.amount),
			fmt.Sprint(expense.date.Format("2006-01-02")),
			fmt.Sprint(expense.category),
		})
	}
	return nil
}

func main() {

	switch os.Args[1] {
	case "add":
		addCmd := flag.NewFlagSet("add", flag.ExitOnError)

		desc := addCmd.String("description", "", "description")
		amount := addCmd.Float64("amount", 0, "amount")
		category := addCmd.String("category", "", "category")

		addCmd.Parse(os.Args[2:])

		err := Add(*desc, *amount, *category)
		if err != nil {
			fmt.Println(err)
			return
		}
		fmt.Println("Added expense successfully")
	case "update":
		updateCmd := flag.NewFlagSet("update", flag.ExitOnError)

		id := updateCmd.Int("id", 0, "id")
		desc := updateCmd.String("description", "", "description")
		amount := updateCmd.Float64("amount", 0, "amount")
		category := updateCmd.String("category", "", "category")

		updateCmd.Parse(os.Args[2:])

		if *id == 0 {
			fmt.Println("Usage: update --id 1 --description \"Description\" --amount \"Amount\" --category \"Category\"")
			fmt.Println("Optional: description, amount, category")
		}

		err := Update(*id, *desc, *amount, *category)
		if err != nil {
			fmt.Println(err)
			return
		}
		fmt.Println("Update expense successfully")
	case "delete":
		deleteCmd := flag.NewFlagSet("delete", flag.ExitOnError)

		id := deleteCmd.Int("id", 0, "id")

		deleteCmd.Parse(os.Args[2:])

		if *id == 0 {
			fmt.Println("Usage: delete --id 1")
		}

		err := Delete(*id)
		if err != nil {
			fmt.Println(err)
			return
		}
		fmt.Println("Delete expense successfully")
	case "summary":
		summaryCmd := flag.NewFlagSet("summary", flag.ExitOnError)

		month := summaryCmd.String("month", "0", "month")

		summaryCmd.Parse(os.Args[2:])

		printSummaryExpensesByMonth(*month)
	case "list":
		listAllExpenses()
	case "set-limit":
		limitsCmd := flag.NewFlagSet("set_limit", flag.ExitOnError)

		month := limitsCmd.String("month", "0", "month")
		limit := limitsCmd.Float64("limit", 0, "limit")

		limitsCmd.Parse(os.Args[2:])

		if *month == "0" {
			fmt.Println("Usage: set-limit --month 8 --limit 500")
		}

		err := setLimit(*month, *limit)
		if err != nil {
			fmt.Println(err)
			return
		}
	case "filter-by-category":
		filterByCategoryCmd := flag.NewFlagSet("filter_by_category", flag.ExitOnError)

		category := filterByCategoryCmd.String("category", "", "category")

		filterByCategoryCmd.Parse(os.Args[2:])

		filterByCategory(*category)
	default:
		fmt.Println("Unknown command")
	}
}
