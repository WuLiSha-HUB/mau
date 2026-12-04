using System;
using System.IO;
using Xunit;
using Mau.Runtime;

namespace Mau.Runtime.Tests
{
    /// <summary>
    /// 热拔插基础设施测试——FlowALC + FlowHandle
    /// </summary>
    public sealed class HotReloadTests
    {
        /// <summary>
        /// 夹具 dll 目录
        /// </summary>
        private static string FixtureDir
        {
            get
            {
                // 从测试输出目录导航到 fixtures/bin/
                string baseDir = AppDomain.CurrentDomain.BaseDirectory;
                string dir = Path.GetFullPath(Path.Combine(baseDir, "..", "..", "..", "fixtures", "bin"));
                return dir;
            }
        }
        /// <summary>
        /// 有效夹具 dll 完整路径（含 IFlow 实现）
        /// </summary>

        private static string ValidDllPath
        {
            get { return Path.Combine(FixtureDir, "FL_ValidFlow.dll"); }
        }
        /// <summary>
        /// 无 IObservableFlow 接口的 dll 路径（负例夹具）
        /// </summary>

        private static string NoInterfaceDllPath
        {
            get { return Path.Combine(FixtureDir, "FL_NoInterface.dll"); }
        }
        /// <summary>
        /// 非 dll 普通文件路径（坏镜像负例）
        /// </summary>

        private static string NotADllPath
        {
            get { return Path.Combine(FixtureDir, "not-a-dll.txt"); }
        }
        /// <summary>
        /// 确保 fixture DLL 已生成——缺失时动态构建（FixtureBuilder 共享入口）
        /// </summary>
        private static void AssertFixturesExist()
        {
            FixtureBuilder.Ensure();
        }
        /// <summary>
        /// 加载有效 dll——返回 IFlow 实例
        /// </summary>

        // ──────────────────────────────────────
        // V1: 加载有效 DLL
        // ──────────────────────────────────────

        [Fact]
        public void Load_ValidDll_ReturnsFlow()
        {
            AssertFixturesExist();
            using FlowHandle handle = FlowHandle.Load(ValidDllPath);
            Assert.NotNull(handle.Flow);
        }
        /// <summary>
        /// 加载产物实现 IObservableFlow 可观测接口
        /// </summary>

        [Fact]
        public void Load_ValidDll_FlowIsObservableFlow()
        {
            AssertFixturesExist();
            using FlowHandle handle = FlowHandle.Load(ValidDllPath);
            IObservableFlow flow = handle.Flow;
            // 产物来自夹具 dll 自身（独立 ALC，非基座回落）——运行时类型身份，非静态类型恒真
            // 程序集名由 PocketCompiler 追加唯一化后缀（如 _bb4705…）——按前缀判定
            Assert.StartsWith("FL_ValidFlow", flow.GetType().Assembly.GetName().Name, StringComparison.Ordinal);
            // 接口面可用——以 IObservableFlow 调用 Tick 不抛
            flow.Tick(0);
        }
        /// <summary>
        /// 无接口 dll 加载——抛 InvalidOperationException
        /// </summary>

        // ──────────────────────────────────────
        // V2: 加载无 IObservableFlow 的 DLL
        // ──────────────────────────────────────

        [Fact]
        public void Load_NoInterface_ThrowsInvalidOperation()
        {
            AssertFixturesExist();
            string path = NoInterfaceDllPath;
            Assert.True(File.Exists(path), "Fixture DLL not found: " + path);

            // FL_NoInterface 不实现 IObservableFlow——Load 应抛 InvalidOperationException
            InvalidOperationException ex = Assert.Throws<InvalidOperationException>(
                () => FlowHandle.Load(path)
            );
            Assert.Contains("IObservableFlow", ex.Message);
        }
        /// <summary>
        /// 不存在的文件加载——抛 FileNotFoundException
        /// </summary>

        // ──────────────────────────────────────
        // V3: DLL 不存在
        // ──────────────────────────────────────

        [Fact]
        public void Load_NonExistentFile_ThrowsFileNotFound()
        {
            string fakePath = Path.Combine(FixtureDir, "nonexistent.dll");
            Assert.Throws<FileNotFoundException>(
                () => FlowHandle.Load(fakePath)
            );
        }
        /// <summary>
        /// 坏镜像加载——抛 BadImageFormatException
        /// </summary>

        // ──────────────────────────────────────
        // V4: 损坏的 DLL
        // ──────────────────────────────────────

        [Fact]
        public void Load_BadImage_ThrowsBadImageFormat()
        {
            // 确保 not-a-dll.txt 存在
            if (!File.Exists(NotADllPath))
            {
                File.WriteAllText(NotADllPath, "this is not a dll");
            }

            Assert.Throws<BadImageFormatException>(
                () => FlowHandle.Load(NotADllPath)
            );
        }
        /// <summary>
        /// 卸载正常完成无异常
        /// </summary>

        // ──────────────────────────────────────
        // V5: TryUnload 回收成功
        // ──────────────────────────────────────

        [Fact]
        public void TryUnload_CompletesWithoutError()
        {
            AssertFixturesExist();
            FlowHandle handle = FlowHandle.Load(ValidDllPath);
            IObservableFlow? flow = handle.Flow;
            flow.Tick(0);
            flow = null;    // 释放局部引用——减少调用方栈帧残留

            // TryUnload 不应抛异常，且完成后 Flow 不可访问
            bool result = handle.TryUnload(5);

            // ⚠️ 不检查 result：TryUnload 的 GC 确认受调用方栈帧引用影响（flow 临时槽可能残留到方法尾），
            // false 不必然泄漏。真实回收断言见 V10 TryUnload_AssemblyWeakRef_ReclaimedAfterScopeExit（作用域外弱引用死亡）。
            Assert.Throws<ObjectDisposedException>(() => handle.Flow);
        }
        /// <summary>
        /// Dispose 后访问——抛 ObjectDisposedException
        /// </summary>

        // ──────────────────────────────────────
        // V7: 已 Dispose 后访问 Flow 抛异常
        // ──────────────────────────────────────

        [Fact]
        public void Flow_AfterDispose_ThrowsObjectDisposed()
        {
            AssertFixturesExist();
            FlowHandle handle = FlowHandle.Load(ValidDllPath);
            handle.Dispose();
            Assert.Throws<ObjectDisposedException>(() => handle.Flow);
        }

        /// <summary>
        /// FlowHandle.SourceDll——热重载按 dll 粒度匹配（D7）
        /// </summary>
        [Fact]
        public void Load_SourceDll_Populated()
        {
            AssertFixturesExist();
            using FlowHandle handle = FlowHandle.Load(ValidDllPath);
            Assert.Equal(Path.GetFullPath(ValidDllPath), handle.SourceDll);
        }

        // ──────────────────────────────────────
        // V10: ALC 真实回收断言——作用域退出后 assembly 弱引用死亡（外部评审补）
        // ──────────────────────────────────────

        /// <summary>
        /// 卸载后 ALC 真实回收——独立作用域加载/卸载，方法返回（栈帧消失）后 GC 循环断言 assembly 弱引用死亡。
        /// 不依赖 TryUnload 返回值（受调用方栈帧引用影响，false 不必然泄漏）——直接验证回收结果。
        /// </summary>
        [Fact]
        public void TryUnload_AssemblyWeakRef_ReclaimedAfterScopeExit()
        {
            AssertFixturesExist();
            WeakReference assemblyRef;
            RunUnloadInScope(out assemblyRef);

            // 作用域外 GC 循环——ALC 内 assembly 弱引用死亡 = ALC 真实回收（长期热重载无泄漏前提）
            for (int i = 0; i < 20; i = i + 1)
            {
                GC.Collect(2, GCCollectionMode.Forced, true, true);
                GC.WaitForPendingFinalizers();
                if (!assemblyRef.IsAlive)
                {
                    break;
                }
            }
            Assert.False(assemblyRef.IsAlive, "卸载后 ALC 应被回收（assembly 弱引用死亡）——否则长期热重载会累积泄漏");
        }

        /// <summary>
        /// V10 辅助——独立作用域加载+卸载+取 Assembly 弱引用（方法返回后调用栈无生成物引用残留）
        /// </summary>
        /// <param name="assemblyRef">ALC 内 assembly 的弱引用</param>
        private static void RunUnloadInScope(out WeakReference assemblyRef)
        {
            FlowHandle handle = FlowHandle.Load(ValidDllPath);
            handle.Flow.Tick(0);
            assemblyRef = new WeakReference(handle.Flow.GetType().Assembly);
            handle.TryUnload(10);
        }

    }
}
