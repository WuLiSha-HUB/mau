using System;
using System.Collections.Generic;
using System.IO;

namespace Mau.Runtime
{
    /// <summary>
    /// 生成物宿主——管理活跃 FlowHandle，支持热替换
    /// </summary>
    public sealed class FlowHost : IDisposable
    {
        /// <summary>
        /// 活跃句柄列表——锁保护（宿主可跨线程访问）
        /// </summary>
        private readonly List<FlowHandle> _handles;

        /// <summary>
        /// 句柄列表锁
        /// </summary>
        private readonly object _lock;

        /// <summary>
        /// 当前活跃的生成物句柄列表——只读快照，迭代期间安全
        /// </summary>
        public IReadOnlyList<FlowHandle> Handles
        {
            get
            {
                lock (_lock)
                {
                    return _handles.ToArray();
                }
            }
        }

        /// <summary>
        /// 构造空宿主
        /// </summary>
        public FlowHost()
        {
            _handles = new List<FlowHandle>();
            _lock = new object();
        }

        /// <summary>
        /// 加载 DLL 并注册到活跃列表
        /// </summary>
        /// <param name="dllPath">FL_xxx.dll 完整路径</param>
        /// <returns>加载句柄</returns>
        public FlowHandle Load(string dllPath)
        {
            FlowHandle handle = FlowHandle.Load(dllPath);
            lock (_lock)
            {
                _handles.Add(handle);
            }
            return handle;
        }

        /// <summary>
        /// 全量加载 DLL（组模式）——dll 内全部 IObservableFlow 实现各一个实例并注册
        /// </summary>
        /// <param name="dllPath">FL_xxx.dll 完整路径</param>
        /// <returns>加载句柄数组（与 dll 内实现一一对应）</returns>
        public FlowHandle[] LoadAll(string dllPath)
        {
            FlowHandle[] handles = FlowHandle.LoadAll(dllPath);
            lock (_lock)
            {
                for (int i = 0; i < handles.Length; i = i + 1)
                {
                    _handles.Add(handles[i]);
                }
            }
            return handles;
        }

        /// <summary>
        /// 卸载所有活跃 Handle
        /// </summary>
        public void UnloadAll()
        {
            lock (_lock)
            {
                for (int i = _handles.Count - 1; i >= 0; i = i - 1)
                {
                    _handles[i].TryUnload(3);
                }
                _handles.Clear();
            }
        }
        /// <summary>
        /// 活跃 Flow 数量
        /// </summary>
        public int Count
        {
            get
            {
                lock (_lock)
                {
                    return _handles.Count;
                }
            }
        }

        /// <summary>
        /// 释放——卸载全部
        /// </summary>
        public void Dispose()
        {
            UnloadAll();
        }
    }
}
