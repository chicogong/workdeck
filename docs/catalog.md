# 工作区目录来源 / Workspace catalog

默认工作区可以直接记录想法、待办和产品档案。要显示已有仓库与文档，在所选**根目录**的 `.workdeck/catalog.json` 指定来源。所有路径相对于根目录。以下示例使用虚构目录，配置文件和实际数据保存在用户自己的工作区。

The catalog is optional. Paths resolve relative to the selected root. A fresh workspace starts with the bundled WorkDeck blueprint and any records you create. The following example adds repositories and a document to the Mac and browser views.

```json
{
  "repoDirs": ["projects"],
  "productsDir": "projects",
  "guides": [
    {"title": "Coastal journal", "path": "guides/journal.md", "category": "Product notes"}
  ]
}
```

| 字段 / Field | 来源 / Source |
| --- | --- |
| `repoDirs` | Directories whose immediate Git checkouts should appear as products. |
| `productsDir` | Directory with an optional README table of repository folder, product name and description. Also identifies products in the manifest. |
| `manifest` | UTF-8 TSV with relative repository path, GitHub URL, management label and group. |
| `guides` | Documents with a title, relative path and category. |
| `productGuides` | Optional directory of product-specific Markdown files named after each repository. |
| `repoIndex`, `workItems` | Optional YAML sources for repository descriptions and historical work. |
| `matrix`, `portfolio` | Optional product matrix and dated portfolio Markdown tables. |
| `selfRepo` | Optional WorkDeck checkout relative to the root. |
