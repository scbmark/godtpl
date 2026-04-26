# godtpl

使用 Go 標準 `text/template` 引擎產生 OpenDocument Text（`.odt`）檔案的 Go 套件。

[English](README.md) | 繁體中文

> [!WARNING]
> 本專案由 AI 輔助開發（Vibe Coding）。程式碼未經完整人工審查，可能存在錯誤、安全漏洞或非預期行為。**請勿在生產環境中使用，風險自負。** 歡迎提交 Issue 或 PR 協助改善。

## 概述

`godtpl` 讓你在 LibreOffice Writer（或任何支援 ODT 的編輯器）中直接撰寫 Go 模版，再於程式執行時填入資料並輸出 `.odt` 文件。套件內部會自動修補 XML，處理編輯器將模版標記切割至多個 XML 元素的情況。

## 功能特色

- 在 ODT 檔內使用標準 Go `text/template` 語法
- 對表格列、儲存格、段落、行內文字與清單項目進行迴圈輸出
- 富文字格式（粗體、斜體、顏色、字體大小等）
- 多行文字，支援換行、Tab 與段落分隔
- 嵌入行內圖片
- 嵌入子文件（合併多個 ODT 檔）
- 用 `StructuredBlock` 在 Go 端建立混合段落與巢狀清單
- 在渲染前分析未宣告的 root-level 變數
- 無外部依賴，僅使用標準函式庫

## 安裝

```sh
go get github.com/scbmark/godtpl
```

## 快速開始

1. 在 LibreOffice Writer 中建立含有佔位符（如 `{{ .name }}`）的模版，儲存為 `template.odt`。
2. 在 Go 程式中渲染：

```go
package main

import (
    "github.com/scbmark/godtpl"
    "log"
)

func main() {
    tpl, err := godtpl.New("template.odt")
    if err != nil {
        log.Fatal(err)
    }

    err = tpl.Render(map[string]any{
        "company": "ACME Corp",
        "year":    2024,
    })
    if err != nil {
        log.Fatal(err)
    }

    err = tpl.SaveTo("output.odt")
    if err != nil {
        log.Fatal(err)
    }
}
```

## 模版語法

模版使用標準 Go `text/template` 語法，直接寫在 ODT 文件內容中。

### 變數替換

```
{{ .name }}
{{ .address }}
{{ .order.total }}        {{/* 巢狀欄位 / map key 存取 */}}
```

### 模版變數

使用 `:=` 宣告區域變數：

```
{{ $label := .firstName }}
Hello, {{ $label }}!

{{ $count := len .items }}
共 {{ $count }} 筆
```

### 條件判斷

```
{{ if .isPremium }}尊榮會員{{ end }}

{{ if .isPremium }}
  尊榮
{{ else }}
  一般
{{ end }}

{{ if gt .score 90 }}優秀{{ else if gt .score 60 }}及格{{ else }}不及格{{ end }}
```

### 迴圈

#### 遍歷 slice

```
{{ range .items }}
  {{ .name }}：{{ .price }}
{{ end }}
```

使用 `$i` 取得索引：

```
{{ range $i, $item := .items }}
  {{ $i }}：{{ $item.name }}
{{ end }}
```

#### 遍歷 map（`map[string]string` / `map[string]any`）

在 context 中傳入 map 值：

```go
err = tpl.Render(map[string]any{
    "attrs": map[string]string{
        "color": "red",
        "size":  "large",
    },
})
```

在模版中遍歷：

```
{{ range $key, $value := .attrs }}
  {{ $key }}：{{ $value }}
{{ end }}
```

> key 的迭代順序為**字母排序**（Go 標準 map range 行為）。

#### 遍歷 ODT 結構元素

當模版語句要控制整個 ODT XML 元素時，可用簡寫前綴移除外層元素：

| 前綴    | 移除的元素              |
|---------|------------------------|
| `{%tr`  | `<table:table-row>`    |
| `{%tc`  | `<table:table-cell>`   |
| `{%p`   | `<text:p>`             |
| `{%s`   | `<text:span>`          |
| `{%li`  | `<text:list-item>`     |
| `{{block` | 佔位 `<text:p>`       |

在 ODT 表格中，將迴圈控制語句放在某一列的第一格：

```
{%tr range .items %}  {%tr end %}
```

該列元素本身會被移除，只保留模版語句。

搭配 map range 使用：

```
{%tr range $key, $value := .attrs %}
  （第一格）{{ $key }}   （第二格）{{ $value }}
{%tr end %}
```

清單項目迴圈範例：

```
{%li range .items %}  {{ . }}  {%li end %}
```

區塊佔位範例：

```
{{block .content }}
```

當替換值本身會輸出 `<text:p>` / `<text:list>` 混合 XML，而不是單純行內文字時，請使用 `{{block ...}}`。

### 跳脫字元 `{{` 與 `}}`

若輸出內容本身需要包含大括號，請使用以下跳脫序列：

| 模版中輸入 | 輸出結果 |
|-----------|--------|
| `{_{`     | `{{`   |
| `}_}`     | `}}`   |

### 內建模版函式

| 函式         | 說明                              |
|--------------|-----------------------------------|
| `xml_escape` | 將字串跳脫為安全的 XML 內容        |
| `xml_safe`   | 直接傳遞已是合法 XML 的值          |

```
{{ xml_escape .userInput }}
```

## API 參考

### 載入模版

```go
// 從檔案路徑載入
tpl, err := godtpl.New("template.odt")

// 從 io.Reader 載入
tpl, err := godtpl.NewFromReader(r)
```

### 渲染與儲存

```go
// 以 context map 渲染
err = tpl.Render(map[string]any{ ... })

// 使用選項渲染（例如：自動跳脫一般字串）
err = tpl.RenderWithOptions(
    map[string]any{ ... },
    godtpl.RenderOptions{AutoEscape: true},
)

// 儲存至檔案
err = tpl.SaveTo("output.odt")

// 儲存至 io.Writer
err = tpl.Save(w)

// 取得 content.xml 中引用但尚未提供的 root-level 變數
vars, err := tpl.GetUndeclaredVariables()
```

同一個 `Template` 實例可以用不同的 context 多次渲染。

### 多行文字 — `Listing`

`Listing` 用於在單一 ODT 文字節點中處理換行與特殊字元。

```go
listing := godtpl.NewListing("第一行\n第二行\n第三行")
```

| 跳脫字元 | ODT 輸出                        |
|---------|--------------------------------|
| `\n`    | `<text:line-break/>`           |
| `\t`    | `<text:tab/>`                  |
| `\a`    | 新段落（沿用相同樣式）           |
| `\f`    | 軟分頁 + 新段落                  |

在模版中使用：
```
{{ .description }}
```

其中 `ctx["description"] = godtpl.NewListing("...")`。

### 富文字 — `RichText` / `R`

`RichText`（別名 `R`）用於以程式碼方式建立行內格式化文字。

```go
rt := godtpl.NewRichText(tpl)
rt.Add("你好 ", godtpl.TextProps{Bold: true})
rt.Add("世界", godtpl.TextProps{Color: "#FF0000", Size: 14})
rt.AddStyled("重要", "Emphasis")  // 使用 ODT 文件中已定義的命名樣式
```

**`TextProps` 欄位：**

| 欄位          | 型別      | 說明                               |
|---------------|----------|------------------------------------|
| `Bold`        | `bool`   | 粗體                               |
| `Italic`      | `bool`   | 斜體                               |
| `Underline`   | `string` | `""`、`"solid"`、`"dotted"` 等     |
| `Strike`      | `bool`   | 刪除線                             |
| `Color`       | `string` | 十六進位色碼，例如 `"#FF0000"`      |
| `Size`        | `float64`| 字體大小（點數）                    |
| `Font`        | `string` | 字體名稱                           |
| `Superscript` | `bool`   | 上標                               |
| `Subscript`   | `bool`   | 下標                               |

```go
ctx["title"] = rt
```

### 富文字段落 — `RichTextParagraph` / `RP`

`RichTextParagraph`（別名 `RP`）用於建立含有可選段落樣式的區塊級段落。

```go
rp := godtpl.NewRichTextParagraph(tpl)
rp.Add(rt, "Heading_20_2")  // 第二個參數為可選的段落樣式名稱
rp.Add(rt2, "")             // 不套用段落樣式
```

### 行內圖片 — `InlineImage`

```go
// 從檔案載入
img, err := godtpl.NewInlineImage(tpl, "logo.png")

// 從 io.Reader 載入
img, err := godtpl.NewInlineImageFromReader(tpl, r, "png")

img.Width  = "4cm"
img.Height = "2cm"
```

```
{{ .logo }}
```

支援格式：PNG、JPG、GIF、BMP、SVG、TIFF、WEBP。

若只設定 `Width` 或 `Height` 其中一個尺寸，`InlineImage` 會在圖片格式可提供原始像素大小時，自動等比推算另一個尺寸。

### 子文件 — `Subdoc`

將另一個 ODT 檔嵌入至輸出文件中。

```go
sd, err := tpl.NewSubdoc("chapter.odt")
ctx["chapter"] = sd
```

```
{{p .chapter }}
```

子文件的樣式會自動加上前綴以避免命名衝突。

### 結構化內容 — `StructuredBlock`

`StructuredBlock` 用來在 Go 端建立混合段落與巢狀清單，並透過 `{{block ...}}` 插入文件。

```go
block := godtpl.NewStructuredBlock(tpl)
_ = block.AddParagraph("Findings:", godtpl.ParagraphOptions{})
_ = block.AddListItem("Authentication", godtpl.ListItemOptions{Level: 1})
_ = block.AddParagraph("Password reset flow", godtpl.ParagraphOptions{InListItem: true})
_ = block.AddListItem("SMS fallback", godtpl.ListItemOptions{Level: 2})

ctx["content"] = block
```

可用元件：

- `StructuredBlock`
- `ParagraphOptions`
- `ListItemOptions`
- `NumberedListStyle`
- `BulletListStyle`
- `LevelSpec`
- `BulletLevelSpec`
- `LabelFollowedBy`

段落縮排樣式與程式化清單樣式會在渲染時自動註冊到 `office:automatic-styles`。

## 系統需求

- Go 1.21+
- 無外部依賴

## 授權

[MIT](LICENSE)
