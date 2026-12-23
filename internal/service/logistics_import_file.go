package service

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

var logisticsImportHeaders = []string{"流水号", "订单号", "物流单号", "物流公司", "物流公司编码"}

const logisticsImportMaxRows = 5000

type logisticsImportRow struct {
	SerialNo    string
	OrderNo     string
	TrackingNo  string
	Carrier     string
	CarrierCode string
}

func parseLogisticsImportFile(filename string, data []byte) ([]logisticsImportRow, error) {
	ext := strings.ToLower(path.Ext(filename))
	var matrix [][]string
	var err error
	switch ext {
	case ".xlsx":
		matrix, err = readXLSXMatrix(data)
	case ".csv", ".txt":
		matrix, err = readCSVMatrix(data)
	default:
		return nil, errors.New("仅支持 xlsx / csv / txt 文件")
	}
	if err != nil {
		return nil, err
	}
	return logisticsRowsFromMatrix(matrix)
}

func logisticsRowsFromMatrix(matrix [][]string) ([]logisticsImportRow, error) {
	headerIdx := -1
	for i, row := range matrix {
		for _, cell := range row {
			if strings.TrimSpace(cell) != "" {
				headerIdx = i
				break
			}
		}
		if headerIdx >= 0 {
			break
		}
	}
	if headerIdx < 0 {
		return nil, errors.New("文件为空")
	}
	index := map[string]int{}
	for i, cell := range matrix[headerIdx] {
		index[strings.TrimSpace(strings.TrimPrefix(cell, "\uFEFF"))] = i
	}
	var missing []string
	for _, header := range logisticsImportHeaders {
		if _, ok := index[header]; !ok {
			missing = append(missing, header)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("模版缺少列：%s", strings.Join(missing, "、"))
	}
	cell := func(row []string, header string) string {
		i := index[header]
		if i >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[i])
	}
	rows := make([]logisticsImportRow, 0)
	for i := headerIdx + 1; i < len(matrix); i++ {
		raw := matrix[i]
		row := logisticsImportRow{
			SerialNo:    cell(raw, "流水号"),
			OrderNo:     cell(raw, "订单号"),
			TrackingNo:  cell(raw, "物流单号"),
			Carrier:     cell(raw, "物流公司"),
			CarrierCode: cell(raw, "物流公司编码"),
		}
		if row.SerialNo == "" && row.OrderNo == "" && row.TrackingNo == "" && row.Carrier == "" && row.CarrierCode == "" {
			continue
		}
		if row.OrderNo == "" || row.TrackingNo == "" {
			return nil, fmt.Errorf("第 %d 行订单号和物流单号不能为空", i+1)
		}
		rows = append(rows, row)
		if len(rows) > logisticsImportMaxRows {
			return nil, fmt.Errorf("单次最多导入 %d 行", logisticsImportMaxRows)
		}
	}
	if len(rows) == 0 {
		return nil, errors.New("没有可导入的数据")
	}
	return rows, nil
}

func readCSVMatrix(data []byte) ([][]string, error) {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	if !utf8.Valid(data) {
		decoded, err := simplifiedchinese.GB18030.NewDecoder().Bytes(data)
		if err != nil {
			return nil, errors.New("文件编码无法识别")
		}
		data = decoded
	}
	reader := csv.NewReader(bytes.NewReader(data))
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	records, err := reader.ReadAll()
	if err != nil {
		return nil, errors.New("无法读取 CSV 文件")
	}
	return records, nil
}

type xlsxWorkbook struct {
	Sheets []struct {
		RID string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
	} `xml:"sheets>sheet"`
}

type xlsxRels struct {
	Rels []struct {
		ID     string `xml:"Id,attr"`
		Target string `xml:"Target,attr"`
	} `xml:"Relationship"`
}

type xlsxSharedStrings struct {
	Items []struct {
		Text string `xml:"t"`
		Runs []struct {
			Text string `xml:"t"`
		} `xml:"r"`
	} `xml:"si"`
}

type xlsxSheet struct {
	Rows []struct {
		R     int `xml:"r,attr"`
		Cells []struct {
			R          string `xml:"r,attr"`
			T          string `xml:"t,attr"`
			V          string `xml:"v"`
			InlineText string `xml:"is>t"`
			InlineRuns []struct {
				Text string `xml:"t"`
			} `xml:"is>r"`
		} `xml:"c"`
	} `xml:"sheetData>row"`
}

func readXLSXMatrix(data []byte) ([][]string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, errors.New("无法读取 Excel 文件")
	}
	files := map[string]*zip.File{}
	for _, f := range zr.File {
		files[strings.TrimPrefix(f.Name, "/")] = f
	}
	read := func(name string, out interface{}) error {
		f, ok := files[name]
		if !ok {
			return fmt.Errorf("missing %s", name)
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		defer rc.Close()
		body, err := io.ReadAll(io.LimitReader(rc, 50<<20))
		if err != nil {
			return err
		}
		return xml.Unmarshal(body, out)
	}

	sheetPath := "xl/worksheets/sheet1.xml"
	var wb xlsxWorkbook
	var rels xlsxRels
	if read("xl/workbook.xml", &wb) == nil && len(wb.Sheets) > 0 && read("xl/_rels/workbook.xml.rels", &rels) == nil {
		for _, rel := range rels.Rels {
			if rel.ID != wb.Sheets[0].RID {
				continue
			}
			target := rel.Target
			if strings.HasPrefix(target, "/") {
				sheetPath = strings.TrimPrefix(target, "/")
			} else {
				sheetPath = path.Join("xl", target)
			}
		}
	}

	var shared xlsxSharedStrings
	_ = read("xl/sharedStrings.xml", &shared)
	sharedStrings := make([]string, len(shared.Items))
	for i, item := range shared.Items {
		if len(item.Runs) > 0 {
			var b strings.Builder
			for _, run := range item.Runs {
				b.WriteString(run.Text)
			}
			sharedStrings[i] = b.String()
		} else {
			sharedStrings[i] = item.Text
		}
	}

	var sheet xlsxSheet
	if err := read(sheetPath, &sheet); err != nil {
		return nil, errors.New("Excel 中没有可读取的工作表")
	}

	matrix := make([][]string, 0, len(sheet.Rows))
	for _, row := range sheet.Rows {
		// 保留空行，方便报错行号和 Excel 一致。
		for row.R > 0 && len(matrix) < row.R-1 {
			matrix = append(matrix, nil)
		}
		cells := []string{}
		for pos, c := range row.Cells {
			idx := pos
			if c.R != "" {
				idx = xlsxColumnIndex(c.R)
			}
			value := c.V
			switch c.T {
			case "s":
				n, err := strconv.Atoi(strings.TrimSpace(c.V))
				if err == nil && n >= 0 && n < len(sharedStrings) {
					value = sharedStrings[n]
				} else {
					value = ""
				}
			case "inlineStr":
				if len(c.InlineRuns) > 0 {
					var b strings.Builder
					for _, run := range c.InlineRuns {
						b.WriteString(run.Text)
					}
					value = b.String()
				} else {
					value = c.InlineText
				}
			case "str", "b", "e":
			default:
				value = normalizeXLSXNumber(value)
			}
			for len(cells) <= idx {
				cells = append(cells, "")
			}
			cells[idx] = value
		}
		matrix = append(matrix, cells)
	}
	return matrix, nil
}

func xlsxColumnIndex(ref string) int {
	idx := 0
	for _, ch := range ref {
		if ch < 'A' || ch > 'Z' {
			if ch >= 'a' && ch <= 'z' {
				ch = ch - 'a' + 'A'
			} else {
				break
			}
		}
		idx = idx*26 + int(ch-'A'+1)
	}
	if idx == 0 {
		return 0
	}
	return idx - 1
}

func normalizeXLSXNumber(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if !strings.ContainsAny(value, "eE.") {
		return value
	}
	f, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return value
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}
