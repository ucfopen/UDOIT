import React, { useState, useEffect } from "react";
import SearchIcon from "../Icons/SearchIcon";

import "../Widgets/FixIssuesFilters.css";
import Combobox from "../Widgets/Combobox";
import RightArrowIcon from "../Icons/RightArrowIcon";

const SEARCH_DEBOUNCE_MS = 500;
const EMPTY_TERMS = [];

export default function AdminFilters({
  t,
  termInfo,
  searchTerm,
  handleSearchTerm,
  navigation,
  accountStack,
  handleAccountSelect,
  setSelectedTerm
}) {

  searchTerm = typeof searchTerm === "string" ? searchTerm : "";
  handleSearchTerm = typeof handleSearchTerm === "function" ? handleSearchTerm : () => {};
  handleAccountSelect = typeof handleAccountSelect === "function" ? handleAccountSelect : () => {};
  setSelectedTerm = typeof setSelectedTerm === "function" ? setSelectedTerm : () => {};
  const terms = Array.isArray(termInfo) ? termInfo : EMPTY_TERMS;
  const accounts = Array.isArray(accountStack) ? accountStack.filter(Boolean) : [];
  const [termOptions, setTermOptions] = useState([])
  const [pendingSearchTerm, setPendingSearchTerm] = useState(searchTerm)

  useEffect(() => {
    setPendingSearchTerm(searchTerm)
  }, [searchTerm])

  useEffect(() => {
    if (pendingSearchTerm === searchTerm) {
      return
    }

    const timeoutId = setTimeout(() => {
      handleSearchTerm(pendingSearchTerm)
    }, SEARCH_DEBOUNCE_MS)

    return () => clearTimeout(timeoutId)
  }, [pendingSearchTerm, searchTerm, handleSearchTerm])

  useEffect(() => {
    setTermOptions(computeSelectOptions(-1));
  }, [termInfo])

  const handleBreadcrumbNav = (index) => {
   if(index >= accounts.length - 1 || !accounts[index + 1]){
      console.log("Cannot go back!")
      return
   }

   handleAccountSelect(accounts[index+1], accounts[index+1].depth)
  }

  const computeSelectOptions = (currentSelection) => {
    const tempOptions = [{ value: -1, name: t("admin.filter.all_terms"), selected: currentSelection === -1}]
      for (const term of terms) {
        if (!term || term.lmsTermId == null) {
          continue;
        }
        tempOptions.push({
          value: term.lmsTermId,
          name: term.termName,
          selected: currentSelection == term.lmsTermId
        })
     }
     return tempOptions
  }

  const handleTermChange = (id, value) => {
    setSelectedTerm(Number(value))

    const tempSelectOptions = computeSelectOptions(value)
    setTermOptions(tempSelectOptions)
  }

  return (
    <div className="filter-container mb-2">    
      <div className="account-navigator flex-row align-items-center">
        {accounts.map((a, i) => (
          <div key={a.lmsAccountId ?? i} className="flex-row align-items-center">
            <div className={`navigation-breadcrumb ${i < accounts.length - 1 ? "linked" : ""}`} onClick={() => handleBreadcrumbNav(i)} >{a.accountName ?? ""}</div>
            {i < accounts.length - 1 ? <RightArrowIcon className='icon-sm gray'/> : ""}
          </div>
        ))}
      </div>
      <div className="terms-filter flex-row gap-2 mt-2">
        {navigation === "courses" && (
          <div className="search-group">
            <input
              value={pendingSearchTerm}
              type="text"
              placeholder={t("filter.label.search")}
              onChange={(e) => setPendingSearchTerm(e.target.value)}
            />
            <SearchIcon className="search-icon icon-sm" />
          </div>
        )}
        <Combobox 
          handleChange={handleTermChange}
          id="term-select"
          isDisabled={false}
          label=""
          options={termOptions}
        />
      </div>
    </div>
  );
}
