# 工作区目录来源 / Workspace catalog

首次使用 `workdeck --catalog-root "/path/to/workspace" init` 或在 Mac 打开工作区，会建立任务目录。没有手工配置时，还会将仓库和可读资料的索引建到数据目录的 `catalog-index.json`。在标准布局下就是 `.workdeck/catalog-index.json`。扫描识别根目录、其下两层内的 Git 检出，以及根目录和仓库的 README、BLUEPRINT、ROADMAP、DESIGN 和 docs 直接包含的 Markdown。扫描时只登记路径，显示产品时会从 README 提取名称和简介，打开资料时读取原文。

使用「工作区设置 → 重新扫描工作区」或 `workdeck --catalog-root "/path/to/workspace" catalog.scan` 更新索引，运行 `catalog` 查看合并后的结果。扫描跳过隐藏目录、符号链接、个人与归档目录、常见依赖和构建目录，并读取扫描范围内的 .ignore 和 .gitignore。已有手工配置在首次打开时优先使用，重新扫描会补充发现结果。配置和索引分别保存。

默认工作区可以直接记录想法、待办和产品档案。要显示已有仓库与文档，在所选**根目录**的 `.workdeck/catalog.json` 指定来源。所有路径相对于根目录。以下示例使用虚构目录，配置文件和实际数据保存在用户自己的工作区。

The catalog is optional. Paths resolve relative to the selected root. Initialization discovers local repositories and Markdown entry points. Use `catalog.scan` to rebuild the separate path index and `catalog` to read the combined library. The following example adds repositories and a document to the Mac and browser views.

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
