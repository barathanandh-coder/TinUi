import tinpyui as tin

app = tin.App(title="TinPyUI Admin Dashboard", width=1440, height=900)

with app:
    with tin.Container(class_="min-h-screen bg-slate-900 text-white flex"):
        with tin.Container(class_="w-64 bg-slate-800 border-r border-slate-700 p-6 flex flex-col gap-6"):
            with tin.Row(align="center", gap=12):
                tin.Icon(name="dashboard", class_="text-cyan-400 text-2xl")
                tin.Heading("Admin Panel", class_="text-xl font-bold")

            with tin.Container(class_="flex flex-col gap-2 mt-4"):
                tin.Button("Overview", class_="text-left px-4 py-2 bg-cyan-500/20 text-cyan-400 rounded-lg font-medium")
                tin.Button("Analytics", class_="text-left px-4 py-2 hover:bg-slate-700 text-slate-300 rounded-lg")
                tin.Button("Users", class_="text-left px-4 py-2 hover:bg-slate-700 text-slate-300 rounded-lg")
                tin.Button("Settings", class_="text-left px-4 py-2 hover:bg-slate-700 text-slate-300 rounded-lg")

        with tin.Container(class_="flex-1 flex flex-col p-8"):
            tin.Heading("System Overview", class_="text-2xl font-bold mb-6")
            with tin.Grid(cols=3, gap=24):
                with tin.Card(class_="p-6 bg-slate-800 rounded-xl border border-slate-700"):
                    tin.Text("Total Revenue", class_="text-sm text-slate-400")
                    tin.Heading("$45,231.89", class_="text-3xl font-bold mt-2 text-cyan-400")
                with tin.Card(class_="p-6 bg-slate-800 rounded-xl border border-slate-700"):
                    tin.Text("Active Users", class_="text-sm text-slate-400")
                    tin.Heading("2,350", class_="text-3xl font-bold mt-2 text-purple-400")
                with tin.Card(class_="p-6 bg-slate-800 rounded-xl border border-slate-700"):
                    tin.Text("Active Sessions", class_="text-sm text-slate-400")
                    tin.Heading("12,234", class_="text-3xl font-bold mt-2 text-indigo-400")

if __name__ == "__main__":
    app.run()
