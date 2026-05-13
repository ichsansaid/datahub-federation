export function Header() {
  return (
    <header className="h-16 bg-white border-b border-gray-200 flex items-center justify-between px-6">
      <div className="flex items-center gap-4">
        <h2 className="text-lg font-semibold text-gray-800">
          Governance Dashboard
        </h2>
      </div>
      <div className="flex items-center gap-4">
        <span className="text-sm text-gray-600">Platform Engineer</span>
        <div className="w-8 h-8 bg-blue-500 rounded-full flex items-center justify-center text-white text-sm font-medium">
          PE
        </div>
      </div>
    </header>
  );
}
