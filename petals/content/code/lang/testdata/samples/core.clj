(ns app.core (:require [clojure.string :as str])) ; c
(defn greet! [name & more]
  (let [n 1/2 s "a\n"]
    (when-not (nil? name) (str/join ", " [name s :key 'sym]))))
(def ok? true)
