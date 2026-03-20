#!/usr/bin/env python3
"""
测试验证脚本 - 检查测试文件结构
"""
import ast
import os
import sys
from pathlib import Path


def check_test_file(filepath):
    """检查测试文件是否有效"""
    try:
        with open(filepath, 'r', encoding='utf-8') as f:
            code = f.read()
        ast.parse(code)
        return True, "OK"
    except SyntaxError as e:
        return False, f"Syntax Error: {e}"
    except Exception as e:
        return False, f"Error: {e}"


def count_test_cases(filepath):
    """统计测试用例数量"""
    try:
        with open(filepath, 'r', encoding='utf-8') as f:
            code = f.read()

        tree = ast.parse(code)

        test_count = 0
        async_test_count = 0

        for node in ast.walk(tree):
            if isinstance(node, ast.FunctionDef):
                if node.name.startswith('test_'):
                    test_count += 1
            elif isinstance(node, ast.AsyncFunctionDef):
                if node.name.startswith('test_'):
                    async_test_count += 1

        return test_count, async_test_count
    except Exception:
        return 0, 0


def main():
    print("=" * 60)
    print("Agent 测试文件验证")
    print("=" * 60)

    tests_dir = Path(__file__).parent
    files = list(tests_dir.rglob("test_*.py")) + list(tests_dir.rglob("*_test.py"))

    results = []
    total_tests = 0
    total_async_tests = 0

    for filepath in sorted(files):
        if "conftest" in filepath.name or "run_tests" in filepath.name:
            continue

        relative_path = filepath.relative_to(tests_dir.parent)
        valid, message = check_test_file(filepath)
        test_count, async_test_count = count_test_cases(filepath)

        total_tests += test_count
        total_async_tests += async_test_count

        status = "✓" if valid else "✗"
        results.append({
            "path": str(relative_path),
            "valid": valid,
            "message": message,
            "tests": test_count + async_test_count,
            "async": async_test_count,
            "status": status,
        })

    # 打印结果
    print(f"\n{'文件':<50} {'状态':<6} {'测试数':<8} {'异步':<8}")
    print("-" * 75)

    for r in results:
        print(f"{r['path']:<50} {r['status']:<6} {r['tests']:<8} {r['async']:<8}")

    print("-" * 75)
    print(f"{'总计':<50} {'':<6} {total_tests:<8} {total_async_tests:<8}")
    print("=" * 75)

    # 统计信息
    valid_files = sum(1 for r in results if r['valid'])
    print(f"\n统计:")
    print(f"  文件总数: {len(results)}")
    print(f"  有效文件: {valid_files}")
    print(f"  测试用例: {total_tests}")
    print(f"  异步测试: {total_async_tests}")

    # 返回状态
    if valid_files == len(results):
        print(f"\n✓ 所有测试文件语法正确")
        return 0
    else:
        print(f"\n✗ {len(results) - valid_files} 个文件存在问题")
        return 1


if __name__ == "__main__":
    sys.exit(main())
