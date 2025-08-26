package main

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"sort"
)

// normalizeKey 保持key原样，不做任何转换
func normalizeKey(key string) string {
	// 直接返回原始key，要求完全匹配
	return key
}

// normalizeJSONObject 递归标准化JSON对象的所有key
func normalizeJSONObject(obj interface{}) interface{} {
	switch v := obj.(type) {
	case map[string]interface{}:
		normalized := make(map[string]interface{})
		for key, value := range v {
			normalizedKey := normalizeKey(key)
			normalized[normalizedKey] = normalizeJSONObject(value)
		}
		return normalized
	case []interface{}:
		normalized := make([]interface{}, len(v))
		for i, item := range v {
			normalized[i] = normalizeJSONObject(item)
		}
		return normalized
	default:
		return v
	}
}

// compareJSONValues 深度比较两个标准化后的JSON值
func compareJSONValues(val1, val2 interface{}) bool {
	// 使用reflect.DeepEqual进行深度比较
	return reflect.DeepEqual(val1, val2)
}

// Difference 表示一个差异项
type Difference struct {
	Path   string      `json:"path"`
	Value1 interface{} `json:"value1"`
	Value2 interface{} `json:"value2"`
	Type   string      `json:"type"` // "different_value", "missing_in_1", "missing_in_2"
}

// findDifferences 递归查找两个标准化JSON对象之间的差异
func findDifferences(obj1, obj2 interface{}, path string) []Difference {
	var differences []Difference

	// 如果两个值类型不同
	if reflect.TypeOf(obj1) != reflect.TypeOf(obj2) {
		differences = append(differences, Difference{
			Path:   path,
			Value1: obj1,
			Value2: obj2,
			Type:   "different_type",
		})
		return differences
	}

	switch v1 := obj1.(type) {
	case map[string]interface{}:
		v2 := obj2.(map[string]interface{})

		// 收集所有唯一的key
		allKeys := make(map[string]bool)
		for key := range v1 {
			allKeys[key] = true
		}
		for key := range v2 {
			allKeys[key] = true
		}

		// 检查每个key
		for key := range allKeys {
			currentPath := path
			if currentPath != "" {
				currentPath += "."
			}
			currentPath += key

			val1, exists1 := v1[key]
			val2, exists2 := v2[key]

			if !exists1 {
				differences = append(differences, Difference{
					Path:   currentPath,
					Value1: nil,
					Value2: val2,
					Type:   "missing_in_1",
				})
			} else if !exists2 {
				differences = append(differences, Difference{
					Path:   currentPath,
					Value1: val1,
					Value2: nil,
					Type:   "missing_in_2",
				})
			} else if !reflect.DeepEqual(val1, val2) {
				// 递归检查嵌套对象
				subDiffs := findDifferences(val1, val2, currentPath)
				if len(subDiffs) == 0 {
					// 如果没有子差异但值不相等，说明是叶子节点的差异
					differences = append(differences, Difference{
						Path:   currentPath,
						Value1: val1,
						Value2: val2,
						Type:   "different_value",
					})
				} else {
					differences = append(differences, subDiffs...)
				}
			}
		}

	case []interface{}:
		v2 := obj2.([]interface{})

		maxLen := len(v1)
		if len(v2) > maxLen {
			maxLen = len(v2)
		}

		for i := 0; i < maxLen; i++ {
			currentPath := fmt.Sprintf("%s[%d]", path, i)

			if i >= len(v1) {
				differences = append(differences, Difference{
					Path:   currentPath,
					Value1: nil,
					Value2: v2[i],
					Type:   "missing_in_1",
				})
			} else if i >= len(v2) {
				differences = append(differences, Difference{
					Path:   currentPath,
					Value1: v1[i],
					Value2: nil,
					Type:   "missing_in_2",
				})
			} else if !reflect.DeepEqual(v1[i], v2[i]) {
				subDiffs := findDifferences(v1[i], v2[i], currentPath)
				if len(subDiffs) == 0 {
					differences = append(differences, Difference{
						Path:   currentPath,
						Value1: v1[i],
						Value2: v2[i],
						Type:   "different_value",
					})
				} else {
					differences = append(differences, subDiffs...)
				}
			}
		}

	default:
		// 基本类型，如果到这里说明值不相等
		if !reflect.DeepEqual(obj1, obj2) {
			differences = append(differences, Difference{
				Path:   path,
				Value1: obj1,
				Value2: obj2,
				Type:   "different_value",
			})
		}
	}

	return differences
}

// getJSONStructure 获取JSON的结构信息（用于调试）
func getJSONStructure(obj interface{}, prefix string) []string {
	var structure []string

	switch v := obj.(type) {
	case map[string]interface{}:
		keys := make([]string, 0, len(v))
		for key := range v {
			keys = append(keys, key)
		}
		sort.Strings(keys)

		for _, key := range keys {
			currentPath := prefix + key
			structure = append(structure, currentPath)
			subStructure := getJSONStructure(v[key], currentPath+".")
			structure = append(structure, subStructure...)
		}
	case []interface{}:
		structure = append(structure, prefix+"[array]")
		if len(v) > 0 {
			subStructure := getJSONStructure(v[0], prefix+"[0].")
			structure = append(structure, subStructure...)
		}
	default:
		structure = append(structure, fmt.Sprintf("%s: %v", prefix, v))
	}

	return structure
}

// CompareJSON 比较两个JSON字符串，忽略key的命名差异
func CompareJSON(json1, json2 string) (bool, error) {
	var obj1, obj2 interface{}

	// 解析第一个JSON
	if err := json.Unmarshal([]byte(json1), &obj1); err != nil {
		return false, fmt.Errorf("解析第一个JSON失败: %v", err)
	}

	// 解析第二个JSON
	if err := json.Unmarshal([]byte(json2), &obj2); err != nil {
		return false, fmt.Errorf("解析第二个JSON失败: %v", err)
	}

	// 标准化两个JSON对象
	normalized1 := normalizeJSONObject(obj1)
	normalized2 := normalizeJSONObject(obj2)

	// 比较标准化后的对象
	return compareJSONValues(normalized1, normalized2), nil
}

// CompareJSONWithDifferences 比较两个JSON并返回所有差异
func CompareJSONWithDifferences(json1, json2 string) (bool, []Difference, error) {
	var obj1, obj2 interface{}

	// 解析JSON
	if err := json.Unmarshal([]byte(json1), &obj1); err != nil {
		return false, nil, fmt.Errorf("解析第一个JSON失败: %v", err)
	}

	if err := json.Unmarshal([]byte(json2), &obj2); err != nil {
		return false, nil, fmt.Errorf("解析第二个JSON失败: %v", err)
	}

	// 标准化
	normalized1 := normalizeJSONObject(obj1)
	normalized2 := normalizeJSONObject(obj2)

	// 查找差异
	differences := findDifferences(normalized1, normalized2, "")

	return len(differences) == 0, differences, nil
} // CompareJSONWithDetails 详细比较两个JSON，返回比较结果和详细信息
func CompareJSONWithDetails(json1, json2 string) (bool, map[string]interface{}, error) {
	result := make(map[string]interface{})

	var obj1, obj2 interface{}

	// 解析JSON
	if err := json.Unmarshal([]byte(json1), &obj1); err != nil {
		return false, nil, fmt.Errorf("解析第一个JSON失败: %v", err)
	}

	if err := json.Unmarshal([]byte(json2), &obj2); err != nil {
		return false, nil, fmt.Errorf("解析第二个JSON失败: %v", err)
	}

	// 标准化
	normalized1 := normalizeJSONObject(obj1)
	normalized2 := normalizeJSONObject(obj2)

	// 获取结构信息
	structure1 := getJSONStructure(normalized1, "")
	structure2 := getJSONStructure(normalized2, "")

	result["structure1"] = structure1
	result["structure2"] = structure2
	result["normalized1"] = normalized1
	result["normalized2"] = normalized2

	// 比较
	isEqual := compareJSONValues(normalized1, normalized2)
	result["isEqual"] = isEqual

	return isEqual, result, nil
}

// readJSONFile 从文件中读取JSON内容
func readJSONFile(filename string) (string, error) {
	content, err := os.ReadFile(filename)
	if err != nil {
		return "", fmt.Errorf("读取文件 %s 失败: %v", filename, err)
	}
	return string(content), nil
}

func main() {
	// 从文件中读取测试用例JSON
	json1, err := readJSONFile("json1.json")
	if err != nil {
		fmt.Printf("读取json1.json失败: %v\n", err)
		return
	}

	json2, err := readJSONFile("json2.json")
	if err != nil {
		fmt.Printf("读取json2.json失败: %v\n", err)
		return
	}

	// 简单比较
	fmt.Println("=== 简单比较 ===")
	isEqual, err := CompareJSON(json1, json2)
	if err != nil {
		fmt.Printf("比较出错: %v\n", err)
		return
	}

	fmt.Printf("两个JSON是否相等（忽略key命名差异）: %v\n", isEqual)

	// 带差异检测的比较
	fmt.Println("\n=== 带差异检测的比较 ===")
	isEqualWithDiff, differences, err := CompareJSONWithDifferences(json1, json2)
	if err != nil {
		fmt.Printf("差异检测出错: %v\n", err)
		return
	}

	fmt.Printf("比较结果: %v\n", isEqualWithDiff)
	if len(differences) > 0 {
		fmt.Println("发现以下差异:")
		for i, diff := range differences {
			fmt.Printf("  差异 %d:\n", i+1)
			fmt.Printf("    路径: %s\n", diff.Path)
			fmt.Printf("    类型: %s\n", diff.Type)
			fmt.Printf("    JSON1的值: %v\n", diff.Value1)
			fmt.Printf("    JSON2的值: %v\n", diff.Value2)
			fmt.Println()
		}
	} else {
		fmt.Println("未发现差异")
	}

	// 详细比较
	fmt.Println("\n=== 详细比较 ===")
	isEqualDetailed, details, err := CompareJSONWithDetails(json1, json2)
	if err != nil {
		fmt.Printf("详细比较出错: %v\n", err)
		return
	}

	fmt.Printf("详细比较结果: %v\n", isEqualDetailed)

	// 打印标准化后的结构
	fmt.Println("\n标准化后的JSON1:")
	normalized1JSON, _ := json.MarshalIndent(details["normalized1"], "", "  ")
	fmt.Println(string(normalized1JSON))

	fmt.Println("\n标准化后的JSON2:")
	normalized2JSON, _ := json.MarshalIndent(details["normalized2"], "", "  ")
	fmt.Println(string(normalized2JSON))
}
