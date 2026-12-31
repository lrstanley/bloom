#include <vector>
template <typename T>
class Stack : public Base {
  public:
    auto push(const T& v) -> void { items_.push_back(std::move(v)); }
    const char* raw = R"(a "raw"
      string)";
    std::vector<T> items_{};
};
