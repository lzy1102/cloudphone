#!/usr/bin/env python3
"""
测试运行脚本

用法:
    python tests/run_tests.py              # 运行所有测试
    python tests/run_tests.py unit         # 只运行单元测试
    python tests/run_tests.py integration  # 只运行集成测试
    python tests/run_tests.py --cov        # 运行测试并生成覆盖率报告
"""
import argparse
import subprocess
import sys
import os


def run_pytest(args):
    """运行 pytest"""
    pytest_args = ["pytest", "-v", "--tb=short"]

    # 添加测试路径
    test_path = os.path.dirname(os.path.abspath(__file__))
    pytest_args.append(test_path)

    # 添加额外参数
    if args.unit:
        pytest_args.extend(["-m", "unit"])
    elif args.integration:
        pytest_args.extend(["-m", "integration"])

    if args.cov:
        pytest_args.extend([
            "--cov=.",
            "--cov-report=term-missing",
            "--cov-report=html:htmlcov",
        ])
        # 排除测试文件本身
        pytest_args.append("--cov-fail-under=50")

    if args.verbose:
        pytest_args.append("-vv")

    if args.verbosity:
        pytest_args.append(f"-{'v' * args.verbosity}")

    # 添加任何额外的参数
    if args.extra:
        pytest_args.extend(args.extra)

    # 运行测试
    result = subprocess.run(pytest_args, sys.exit(os.EX_USAGE))
    return result.returncode


def main():
    parser = argparse.ArgumentParser(description="Agent 测试运行器")
    parser.add_argument(
        "scope",
        nargs="?",
        choices=["all", "unit", "integration"],
        default="all",
        help="测试范围 (默认: all)"
    )
    parser.add_argument("--cov", action="store_true", help="生成覆盖率报告")
    parser.add_argument("--verbose", "-v", action="store_true", help="详细输出")
    parser.add_argument("--verbosity", type=int, choices=[1, 2, 3], help="详细程度 (1-3)")
    parser.add_argument(
        "extra",
        nargs=argparse.REMAINDER,
        help="额外的 pytest 参数"
    )

    args = parser.parse_args()

    # 映射 scope 到对应的标志
    if args.scope == "unit":
        args.unit = True
        args.integration = False
    elif args.scope == "integration":
        args.unit = False
        args.integration = True
    else:
        args.unit = False
        args.integration = False

    return run_pytest(args)


if __name__ == "__main__":
    sys.exit(main())
